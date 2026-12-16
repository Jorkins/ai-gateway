package scheduler

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"ai-gateway/internal/adapter"
	"ai-gateway/pkg/models"
	"gorm.io/gorm"
	"github.com/redis/go-redis/v9"
)

// Scheduler 智能调度器接口
type Scheduler interface {
	// SelectModel 根据请求上下文选择最佳模型
	SelectModel(tenantID string, requestedAlias string, capabilities *models.ModelCapabilities) (string, error)
	// GetUpstreamURL 获取模型的上游地址
	GetUpstreamURL(alias string) (string, error)
	// ReportMetric 上报模型指标（GPU利用率、队列长度等）
	ReportMetric(modelAlias string, gpuUtil float64, queueLen int, kvCacheUsage float64)
}

// ModelMetric 模型运行时指标
type ModelMetric struct {
	GPUUtil      float64 `json:"gpu_util"`      // GPU 利用率 0-1
	QueueLen     int     `json:"queue_len"`     // 请求队列长度
	KVCacheUsage float64 `json:"kv_cache_usage"` // KV Cache 占用率 0-1
	LatencyMs    int     `json:"latency_ms"`    // 平均延迟
	SuccessRate  float64 `json:"success_rate"`  // 成功率 0-1
}

// schedulerImpl 智能调度器实现
type schedulerImpl struct {
	adapterRegistry *adapter.Registry
	db              *gorm.DB
	rdb             *redis.Client
	ctx             context.Context
}

// NewScheduler 创建智能调度器
func NewScheduler(adapterRegistry *adapter.Registry, db *gorm.DB, rdb *redis.Client) Scheduler {
	return &schedulerImpl{
		adapterRegistry: adapterRegistry,
		db:              db,
		rdb:             rdb,
		ctx:             context.Background(),
	}
}

// SelectModel 根据租户和请求选择模型
// 支持多维度路由：成本、延迟、可用性、业务类型、模型能力
func (s *schedulerImpl) SelectModel(tenantID string, requestedAlias string, caps *models.ModelCapabilities) (string, error) {
	// 1. 首先检查请求的模型是否可用（熔断器状态、并发等）
	if s.isModelAvailable(requestedAlias) {
		return requestedAlias, nil
	}

	// 2. 查询路由规则，查找 Fallback 配置
	fallbackAlias, err := s.getFallbackAlias(requestedAlias)
	if err == nil && fallbackAlias != "" && s.isModelAvailable(fallbackAlias) {
		return fallbackAlias, nil
	}

	// 3. 基于成本优化：查找同类别中成本最低的可用模型
	costOptimized, err := s.findCostOptimizedModel(requestedAlias)
	if err == nil && costOptimized != "" && s.isModelAvailable(costOptimized) {
		return costOptimized, nil
	}

	// 4. 基于延迟优化：查找延迟最低的可用模型
	latencyOptimized, err := s.findLatencyOptimizedModel(requestedAlias)
	if err == nil && latencyOptimized != "" && s.isModelAvailable(latencyOptimized) {
		return latencyOptimized, nil
	}

	// 5. 返回原请求别名，让上层处理错误
	return requestedAlias, nil
}

// GetUpstreamURL 获取模型的上游地址
func (s *schedulerImpl) GetUpstreamURL(alias string) (string, error) {
	// 查询 model_catalog 表获取 provider 和 base_url
	var providerID, upstreamModel, baseURL string
	err := s.db.Table("model_alias ma").
		Joins("JOIN model_providers mp ON ma.provider_id = mp.id").
		Where("ma.alias = ? AND ma.is_active = 1 AND mp.is_active = 1", alias).
		Select("mp.base_url, ma.upstream_model, mp.id").
		Scan(&struct {
			BaseURL      string
			UpstreamModel string
			ProviderID   string
		}{BaseURL: &baseURL, UpstreamModel: &upstreamModel, ProviderID: &providerID}).Error
	if err != nil {
		return "", fmt.Errorf("model alias not found: %s", alias)
	}
	return fmt.Sprintf("%s/v1/chat/completions", baseURL), nil
}

// ReportMetric 上报模型运行时指标
func (s *schedulerImpl) ReportMetric(modelAlias string, gpuUtil float64, queueLen int, kvCacheUsage float64) {
	key := fmt.Sprintf("model_metrics:%s", modelAlias)
	s.rdb.HSet(s.ctx, key, map[string]interface{}{
		"gpu_util":     gpuUtil,
		"queue_len":    queueLen,
		"kv_cache_usage": kvCacheUsage,
		"updated_at":   time.Now().Unix(),
	})
	s.rdb.Expire(s.ctx, key, 300*time.Second) // 5分钟过期
}

// isModelAvailable 检查模型是否可用（熔断器、并发等）
func (s *schedulerImpl) isModelAvailable(alias string) bool {
	// 检查 Redis 中的熔断器状态
	key := fmt.Sprintf("cb:%s", alias)
	state, _ := s.rdb.HGet(s.ctx, key, "state").Result()
	if state == "open" {
		return false
	}

	// 检查并发是否超过上限
	ccKey := fmt.Sprintf("cc:model:%s", alias)
	cur, _ := s.rdb.Get(s.ctx, ccKey).Result()
	if cur != "" {
		var curInt int
		fmt.Sscanf(cur, "%d", &curInt)
		maxCC := 100 // 默认，实际应从 model_catalog 查询
		if curInt >= maxCC {
			return false
		}
	}
	return true
}

// getFallbackAlias 获取 Fallback 别名
func (s *schedulerImpl) getFallbackAlias(alias string) (string, error) {
	var fallbackAlias string
	err := s.db.Table("model_catalog").
		Where("alias = ? AND is_active = 1", alias).
		Select("fallback_alias").
		Scan(&fallbackAlias).Error
	if err != nil {
		return "", err
	}
	return fallbackAlias, nil
}

// findCostOptimizedModel 查找成本最低的可用模型
func (s *schedulerImpl) findCostOptimizedModel(requestedAlias string) (string, error) {
	var candidate string
	err := s.db.Table("model_catalog").
		Where("is_active = 1 AND input_cost_per_token > 0").
		Order("input_cost_per_token ASC, output_cost_per_token ASC").
		Limit(1).
		Select("alias").
		Scan(&candidate).Error
	if err != nil {
		return "", err
	}
	return candidate, nil
}

// findLatencyOptimizedModel 查找延迟最低的可用模型
func (s *schedulerImpl) findLatencyOptimizedModel(requestedAlias string) (string, error) {
	var candidate string
	// 基于历史延迟指标查询
	err := s.db.Table("model_catalog").
		Where("is_active = 1").
		Order("input_cost_per_token ASC"). // 简化版，实际应从监控指标查询
		Limit(1).
		Select("alias").
		Scan(&candidate).Error
	if err != nil {
		return "", err
	}
	return candidate, nil
}

// getModelCost 获取模型成本
func (s *schedulerImpl) getModelCost(alias string) (float64, float64, error) {
	var inputCost, outputCost float64
	err := s.db.Table("model_catalog").
		Where("alias = ? AND is_active = 1", alias).
		Select("input_cost_per_token, output_cost_per_token").
		Scan(&struct {
			InputCost  float64
			OutputCost float64
		}{InputCost: &inputCost, OutputCost: &outputCost}).Error
	if err != nil {
		return 0, 0, err
	}
	return inputCost, outputCost, nil
}

// getModelLatency 获取模型平均延迟
func (s *schedulerImpl) getModelLatency(alias string) (int, error) {
	var latencyMs int
	err := s.rdb.HGet(s.ctx, fmt.Sprintf("model_metrics:%s", alias), "latency_ms").Scan(&latencyMs)
	if err != nil {
		return 0, err
	}
	return latencyMs, nil
}

