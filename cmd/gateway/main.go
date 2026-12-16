package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"ai-gateway/internal/adapter"
	"ai-gateway/internal/auth"
	"ai-gateway/internal/audit"
	"ai-gateway/internal/billing"
	"ai-gateway/internal/breaker"
	"ai-gateway/internal/concurrency"
	"ai-gateway/internal/config"
	"ai-gateway/internal/guardrail"
	"ai-gateway/internal/prompt"
	"ai-gateway/internal/proxy"
	"ai-gateway/internal/ratelimit"
	"ai-gateway/internal/scheduler"
	"ai-gateway/internal/semantic_cache"
	"ai-gateway/pkg/observability"
	"ai-gateway/web"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	cfgPath := "configs/config.yaml"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 初始化数据库
	db, err := initDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}

	// 初始化 Redis
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisURL,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Fatalf("连接 Redis 失败: %v", err)
	}

	// 初始化观测
	if cfg.EnableMetrics {
		observability.InitPrometheus()
	}

	// 初始化各模块
	authMgr := auth.NewAuthManager(db)
	limiter := ratelimit.NewTokenLimiter(rdb)
	brk := breaker.NewBreaker(rdb, cfg.FallbackStrategy.FailureThreshold, time.Duration(cfg.FallbackStrategy.CooldownSeconds)*time.Second)
	ctrl := concurrency.NewController(rdb)
	recorder := billing.NewRecorder(db)
	costCalc := billing.NewCostCalculator(db)
	guard := guardrail.NewGuardrail(db)
	promptMgr := prompt.NewPromptManager(db)
	tracer := observability.NewTracer(cfg.Langfuse.PublicKey, cfg.Langfuse.SecretKey, cfg.Langfuse.Host)
	auditLogger := audit.NewAuditLogger(db)

	// 模型适配器注册表
	adapterRegistry := adapter.NewRegistry()
	adapterRegistry.Register("openai", adapter.NewOpenAIAdapter())
	// 可继续注册其他供应商：anthropic, bedrock, vertex, ollama 等

	// 智能调度器
	sched := scheduler.NewScheduler(adapterRegistry, db, rdb)

	// 语义缓存（可选，若未配置向量化器则降级为无缓存）
	semCache := semantic_cache.NewSemanticCache(rdb, nil)

	// 代理核心
	pxy := proxy.NewProxy(
		cfg, authMgr, limiter, brk, ctrl, sched, recorder, guard,
		promptMgr, tracer, semCache, auditLogger, adapterRegistry, db, rdb,
	)

	// Web 服务
	engine := web.NewEngine(cfg, pxy)

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.GetServerPort()),
		Handler: engine,
	}

	go func() {
		log.Printf("AI Gateway 启动，监听端口 %d", cfg.GetServerPort())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)
	<-quit
	log.Println("正在关闭 AI Gateway...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("服务关闭异常: %v", err)
	}
	log.Println("AI Gateway 已安全退出")
}

// initDB 初始化 MySQL 连接
func initDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(10)
	return db, nil
}

// 确保 costCalc 被引用（避免未使用警告）
var _ = billing.NewCostCalculator(db)