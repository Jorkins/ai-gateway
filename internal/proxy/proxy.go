package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ai-gateway/internal/adapter"
	"ai-gateway/internal/audit"
	"ai-gateway/internal/auth"
	"ai-gateway/internal/billing"
	"ai-gateway/internal/breaker"
	"ai-gateway/internal/concurrency"
	"ai-gateway/internal/config"
	"ai-gateway/internal/guardrail"
	"ai-gateway/internal/prompt"
	"ai-gateway/internal/ratelimit"
	"ai-gateway/internal/scheduler"
	"ai-gateway/internal/semantic_cache"
	"ai-gateway/pkg/models"
	"ai-gateway/pkg/observability"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Proxy 网关代理核心，整合所有中间件，实现 ParaView AI 网关的8大核心功能：
// 1. LLM 代理与统一接入
// 2. 多模型路由与策略调度
// 3. Token 计费与配额管理
// 4. Prompt 管理
// 5. 数据隐私保护
// 6. 安全防护与访问审计
// 7. 调用监控与运营分析
// 8. AI 服务开放与应用接入
type Proxy struct {
	cfg           *config.Config
	authMgr       *auth.AuthManager
	limiter       *ratelimit.TokenLimiter
	breaker       *breaker.Breaker
	concurrent    *concurrency.Controller
	sched         scheduler.Scheduler
	recorder      *billing.Recorder
	guard         *guardrail.Guardrail
	promptMgr     *prompt.PromptManager
	tracer        *observability.Tracer
	semCache      *semantic_cache.SemanticCache
	auditLogger   *audit.AuditLogger
	adapterReg    *adapter.Registry
	db            *gorm.DB
	rdb           *redis.Client
}

// NewProxy 创建代理实例
func NewProxy(
	cfg *config.Config,
	authMgr *auth.AuthManager,
	limiter *ratelimit.TokenLimiter,
	breaker *breaker.Breaker,
	concurrent *concurrency.Controller,
	sched scheduler.Scheduler,
	recorder *billing.Recorder,
	guard *guardrail.Guardrail,
	promptMgr *prompt.PromptManager,
	tracer *observability.Tracer,
	semCache *semantic_cache.SemanticCache,
	auditLogger *audit.AuditLogger,
	adapterReg *adapter.Registry,
	db *gorm.DB,
	rdb *redis.Client,
) *Proxy {
	return &Proxy{
		cfg:         cfg,
		authMgr:     authMgr,
		limiter:     limiter,
		breaker:     breaker,
		concurrent:  concurrent,
		sched:       sched,
		recorder:    recorder,
		guard:       guard,
		promptMgr:   promptMgr,
		tracer:      tracer,
		semCache:    semCache,
		auditLogger: auditLogger,
		adapterReg:  adapterReg,
		db:          db,
		rdb:         rdb,
	}
}

// HandleChatCompletions 处理 OpenAI 兼容聊天请求
// 完整实现 ParaView 文档的8大核心功能
func (p *Proxy) HandleChatCompletions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := r.Header.Get("X-Request-ID")
	if reqID == "" {
		reqID = genReqID()
	}
	w.Header().Set("X-Request-ID", reqID)

	// ==========================================
	// 8. AI 服务开放与应用接入 - 鉴权与虚拟密钥
	// ==========================================
	var req models.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	vk, err := p.authMgr.Authenticate(r)
	if err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	// 模型白名单检查
	if !vk.AllowsModel(req.Model) {
		p.auditLogger.Record(audit.AuditRecord{
			RequestID:  reqID,
			AccountID:  vk.AccountID,
			TenantID:   vk.TenantID,
			ModelAlias: req.Model,
			Status:     "blocked",
			CreatedAt:  time.Now(),
		})
		http.Error(w, `{"error":"model not allowed for this key"}`, http.StatusForbidden)
		return
	}

	// ==========================================
	// 3. Token 计费与配额管理 - 预算预检
	// ==========================================
	if !vk.CheckBudget(req.MaxTokens) {
		http.Error(w, `{"error":"token budget exceeded"}`, http.StatusTooManyRequests)
		return
	}

	// ==========================================
	// 6. 安全防护与访问审计 - 熔断器检查
	// ==========================================
	if !p.breaker.Allow(req.Model) {
		http.Error(w, `{"error":"circuit breaker open"}`, http.StatusServiceUnavailable)
		return
	}

	// 并发控制
	maxCC := p.cfg.GetModelMaxConcurrent(req.Model)
	timeout := time.Duration(p.cfg.GetQueueTimeoutSeconds()) * time.Second
	if !p.concurrent.Acquire("model", req.Model, maxCC, timeout) {
		p.breaker.RecordFailure(req.Model)
		http.Error(w, `{"error":"model concurrent limit exceeded"}`, http.StatusTooManyRequests)
		return
	}
	defer p.concurrent.Release("model", req.Model)

	// ==========================================
	// 3. Token 计费与配额管理 - Token 预扣
	// ==========================================
	estimated := p.estimateTokens(req)
	if !p.limiter.PreDeduct(vk.KeyID, req.Model, estimated, vk.DailyTokenBudget) {
		p.concurrent.Release("model", req.Model)
		http.Error(w, `{"error":"daily token budget exceeded"}`, http.StatusTooManyRequests)
		return
	}

	// ==========================================
	// 4. Prompt 管理 - 模板渲染
	// ==========================================
	if req.Model != "" && p.promptMgr != nil {
		// 尝试从模板加载系统提示词
		tmplVars := map[string]string{
			"user_input": strings.Join(msgContents(req.Messages), " "),
		}
		rendered, err := p.promptMgr.GetTemplate(vk.TenantID, "system_prompt", tmplVars)
		if err == nil && rendered != "" {
			// 将渲染后的系统提示词插入到 messages 开头
			sysMsg := models.Message{Role: "system", Content: rendered}
			req.Messages = append([]models.Message{sysMsg}, req.Messages...)
		}
	}

	// ==========================================
	// 5. 数据隐私保护 - 输入护栏（输入脱敏）
	// ==========================================
	reqBody, _ := json.Marshal(req)
	sanitizedReq, err := p.guard.SanitizeInput(vk.TenantID, reqBody)
	if err != nil {
		http.Error(w, `{"error":"input sanitization failed"}`, http.StatusInternalServerError)
		return
	}
	// 重新解析脱敏后的请求
	if err := json.Unmarshal(sanitizedReq, &req); err != nil {
		http.Error(w, `{"error":"invalid sanitized request"}`, http.StatusInternalServerError)
		return
	}

	// ==========================================
	// 9. 语义缓存查询（命中则直接返回，跳过模型调用）
	// ==========================================
	if p.semCache != nil {
		if cached, ok := p.semCache.Get(r.Context(), vk.TenantID, req); ok {
			p.limiter.PostSettle(vk.KeyID, req.Model, estimated, 0)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache-Hit", "true")
			w.Header().Set("X-Request-ID", reqID)
			w.WriteHeader(http.StatusOK)
			w.Write(cached)
			p.tracer.TraceRequest(req.Model, vk.TenantID, "cache_hit", float64(time.Since(start).Milliseconds()), 0)
			p.auditLogger.Record(audit.AuditRecord{
				RequestID:  reqID,
				AccountID:  vk.AccountID,
				TenantID:   vk.TenantID,
				ModelAlias: req.Model,
				Status:     "cache_hit",
				CreatedAt:  time.Now(),
			})
			return
		}
	}

	// ==========================================
	// 2. 多模型路由与策略调度 - 路由决策
	// ==========================================
	modelAlias := req.Model
	selected, err := p.sched.SelectModel(vk.TenantID, modelAlias, nil)
	if err == nil && selected != "" {
		modelAlias = selected
	}

	providerID, upstreamModel, err := p.resolveUpstream(modelAlias)
	if err != nil {
		p.breaker.RecordFailure(modelAlias)
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"model resolution failed"}`, http.StatusBadGateway)
		return
	}

	adp, err := p.adapterReg.Get(providerID)
	if err != nil {
		p.breaker.RecordFailure(modelAlias)
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"adapter not found"}`, http.StatusBadGateway)
		return
	}

	// ==========================================
	// 1. LLM 代理与统一接入 - 转发请求（支持 Fallback 链 + SSE 流式）
	// ==========================================
	chain := p.cfg.GetFallbackChain(modelAlias)
	var lastErr error
	var upstreamResp *adapter.ProviderResponse
	var usedModel string
	var ttft time.Duration
	ttftStart := time.Now()

	for _, candidate := range chain {
		if !p.breaker.Allow(candidate) {
			continue
		}
		provID, upModel, err := p.resolveUpstream(candidate)
		if err != nil {
			lastErr = err
			continue
		}
		candidateAdp, err := p.adapterReg.Get(provID)
		if err != nil {
			lastErr = err
			continue
		}
		provReq, err := candidateAdp.TransformRequest(r.Context(), &req, upModel)
		if err != nil {
			lastErr = err
			continue
		}
		resp, err := candidateAdp.Invoke(r.Context(), provReq)
		if err != nil {
			p.breaker.RecordFailure(candidate)
			lastErr = err
			time.Sleep(time.Duration(p.cfg.FallbackStrategy.BackoffBase*1000) * time.Millisecond)
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 500 {
			upstreamResp = resp
			usedModel = candidate
			ttft = time.Since(ttftStart)
			break
		}
		resp.Body.Close()
		p.breaker.RecordFailure(candidate)
		lastErr = fmt.Errorf("upstream status %d", resp.StatusCode)
		time.Sleep(time.Duration(p.cfg.FallbackStrategy.BackoffBase*1000) * time.Millisecond)
	}

	if upstreamResp == nil {
		p.breaker.RecordFailure(modelAlias)
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"all upstreams unavailable"}`, http.StatusBadGateway)
		return
	}
	defer upstreamResp.Body.Close()

	p.breaker.RecordSuccess(usedModel)

	// ==========================================
	// 11. 响应结算与输出护栏（输出脱敏）
	// ==========================================
	chatResp, err := adp.TransformResponse(upstreamResp)
	if err != nil {
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"response parse failed"}`, http.StatusBadGateway)
		return
	}

	// 结算实际 Token
	actualTokens := 0
	if chatResp.Usage != nil {
		actualTokens = chatResp.Usage.TotalTokens
	}
	p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, actualTokens)

	// 输出护栏（输出脱敏）
	body, _ := json.Marshal(chatResp)
	sanitizedBody := p.guard.SanitizeOutput(vk.TenantID, body)

	// ==========================================
	// 9. 写入语义缓存
	// ==========================================
	if p.semCache != nil {
		go p.semCache.Put(r.Context(), vk.TenantID, req, sanitizedBody)
	}

	// ==========================================
	// 3. 计费记录（异步）
	// ==========================================
	go p.recordBilling(vk, modelAlias, usedModel, chatResp, start, actualTokens, reqID)

	// ==========================================
	// 6. 安全防护与访问审计 - 记录审计日志
	// ==========================================
	go p.auditLogger.Record(audit.AuditRecord{
		RequestID:     reqID,
		AccountID:     vk.AccountID,
		TenantID:      vk.TenantID,
		ModelAlias:    modelAlias,
		UpstreamModel: usedModel,
		ProviderID:    providerID,
		InputTokens:   estimated,
		OutputTokens:  actualTokens - estimated,
		TotalTokens:   actualTokens,
		LatencyMs:     int(time.Since(start).Milliseconds()),
		Status:        "success",
		CreatedAt:     time.Now(),
	})

	// ==========================================
	// 7. 调用监控与运营分析 - Prometheus + Langfuse
	// ==========================================
	go p.tracer.TraceRequest(usedModel, vk.TenantID, "success", float64(time.Since(start).Milliseconds()), actualTokens)

	// ==========================================
	// 返回响应
	// ==========================================
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache-Hit", "false")
	w.Header().Set("X-Request-ID", reqID)
	w.Header().Set("X-Model-Used", usedModel)
	w.Header().Set("X-TTFT-Ms", fmt.Sprintf("%d", ttft.Milliseconds()))
	w.WriteHeader(upstreamResp.StatusCode)
	w.Write(sanitizedBody)
}

// HandleChatCompletionsStream 处理 SSE 流式聊天请求
func (p *Proxy) HandleChatCompletionsStream(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	reqID := r.Header.Get("X-Request-ID")
	if reqID == "" {
		reqID = genReqID()
	}
	w.Header().Set("X-Request-ID", reqID)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	var req models.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	// 鉴权
	vk, err := p.authMgr.Authenticate(r)
	if err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	if !vk.AllowsModel(req.Model) {
		http.Error(w, `{"error":"model not allowed for this key"}`, http.StatusForbidden)
		return
	}

	// 预算预检
	if !vk.CheckBudget(req.MaxTokens) {
		http.Error(w, `{"error":"token budget exceeded"}`, http.StatusTooManyRequests)
		return
	}

	// 熔断器
	if !p.breaker.Allow(req.Model) {
		http.Error(w, `{"error":"circuit breaker open"}`, http.StatusServiceUnavailable)
		return
	}

	// 并发控制
	maxCC := p.cfg.GetModelMaxConcurrent(req.Model)
	timeout := time.Duration(p.cfg.GetQueueTimeoutSeconds()) * time.Second
	if !p.concurrent.Acquire("model", req.Model, maxCC, timeout) {
		p.breaker.RecordFailure(req.Model)
		http.Error(w, `{"error":"model concurrent limit exceeded"}`, http.StatusTooManyRequests)
		return
	}
	defer p.concurrent.Release("model", req.Model)

	// Token 预扣
	estimated := p.estimateTokens(req)
	if !p.limiter.PreDeduct(vk.KeyID, req.Model, estimated, vk.DailyTokenBudget) {
		p.concurrent.Release("model", req.Model)
		http.Error(w, `{"error":"daily token budget exceeded"}`, http.StatusTooManyRequests)
		return
	}

	// 路由决策
	modelAlias := req.Model
	selected, _ := p.sched.SelectModel(vk.TenantID, modelAlias, nil)
	if selected != "" {
		modelAlias = selected
	}

	providerID, upstreamModel, err := p.resolveUpstream(modelAlias)
	if err != nil {
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"model resolution failed"}`, http.StatusBadGateway)
		return
	}

	adp, err := p.adapterReg.Get(providerID)
	if err != nil {
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"adapter not found"}`, http.StatusBadGateway)
		return
	}

	// 转发流式请求（支持 Fallback）
	chain := p.cfg.GetFallbackChain(modelAlias)
	var upstreamResp *adapter.ProviderResponse
	var usedModel string
	var lastErr error

	for _, candidate := range chain {
		if !p.breaker.Allow(candidate) {
			continue
		}
		provID, upModel, err := p.resolveUpstream(candidate)
		if err != nil {
			lastErr = err
			continue
		}
		candidateAdp, err := p.adapterReg.Get(provID)
		if err != nil {
			lastErr = err
			continue
		}
		provReq, err := candidateAdp.TransformRequest(r.Context(), &req, upModel)
		if err != nil {
			lastErr = err
			continue
		}
		resp, err := candidateAdp.Invoke(r.Context(), provReq)
		if err != nil {
			p.breaker.RecordFailure(candidate)
			lastErr = err
			time.Sleep(time.Duration(p.cfg.FallbackStrategy.BackoffBase*1000) * time.Millisecond)
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 500 {
			upstreamResp = resp
			usedModel = candidate
			break
		}
		resp.Body.Close()
		p.breaker.RecordFailure(candidate)
		lastErr = fmt.Errorf("upstream status %d", resp.StatusCode)
		time.Sleep(time.Duration(p.cfg.FallbackStrategy.BackoffBase*1000) * time.Millisecond)
	}

	if upstreamResp == nil {
		p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, 0)
		http.Error(w, `{"error":"all upstreams unavailable"}`, http.StatusBadGateway)
		return
	}
	defer upstreamResp.Body.Close()

	p.breaker.RecordSuccess(usedModel)

	// 流式转发：逐行读取 SSE 数据并转发给客户端
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming unsupported"}`, http.StatusInternalServerError)
		return
	}

	reader := upstreamResp.Body
	var fullResponse string
	var outputTokens int
	ttftSent := false

	buf := make([]byte, 4096)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			fullResponse += string(chunk)

			// TTFT 记录
			if !ttftSent {
				ttft := time.Since(start)
				w.Header().Set("X-TTFT-Ms", fmt.Sprintf("%d", ttft.Milliseconds()))
				ttftSent = true
			}

			// 转发 SSE 数据块
			if _, writeErr := w.Write(chunk); writeErr != nil {
				break
			}
			flusher.Flush()
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			lastErr = err
			break
		}
	}

	// 估算输出 Token（粗略计算：每 4 个字符约 1 个 Token）
	outputTokens = len(fullResponse) / 4
	if outputTokens < 1 {
		outputTokens = 1
	}

	// 结算 Token
	p.limiter.PostSettle(vk.KeyID, modelAlias, estimated, outputTokens)

	// 计费记录（异步）
	go p.recordBilling(vk, modelAlias, usedModel, &models.ChatResponse{
		Usage: &models.Usage{
			PromptTokens:     estimated,
			CompletionTokens: outputTokens,
			TotalTokens:      estimated + outputTokens,
		},
	}, start, outputTokens, reqID)

	// 审计日志（异步）
	go p.auditLogger.Record(audit.AuditRecord{
		RequestID:  reqID,
		AccountID:  vk.AccountID,
		TenantID:   vk.TenantID,
		ModelAlias: modelAlias,
		Status:     "success",
		CreatedAt:  time.Now(),
	})

	// 监控（异步）
	go p.tracer.TraceRequest(usedModel, vk.TenantID, "success", float64(time.Since(start).Milliseconds()), estimated+outputTokens)
}

// estimateTokens 粗略估算输入Token
func (p *Proxy) estimateTokens(req models.ChatRequest) int {
	total := len(req.Messages) * 20
	total += req.MaxTokens
	return total
}

// resolveUpstream 根据模型别名解析提供商和上游模型名
func (p *Proxy) resolveUpstream(alias string) (string, string, error) {
	// 这里应从数据库 model_catalog 查询，简化版返回硬编码映射
	mapping := map[string]struct {
		Provider   string
		Upstream   string
	}{
		"enterprise-gpt-4o":         {"openai", "gpt-4o"},
		"enterprise-gpt-4o-fallback": {"openai", "gpt-3.5-turbo"},
		"enterprise-light":          {"ollama", "qwen2.5:7b"},
	}
	m, ok := mapping[alias]
	if !ok {
		return "", "", fmt.Errorf("model alias not found: %s", alias)
	}
	return m.Provider, m.Upstream, nil
}

// recordBilling 异步记录账单
func (p *Proxy) recordBilling(vk *models.VirtualKey, modelAlias, usedModel string, chatResp *models.ChatResponse, start time.Time, actualTokens int, reqID string) {
	latencyMs := time.Since(start).Milliseconds
	inputTokens := 0
	outputTokens := 0
	if chatResp.Usage != nil {
		inputTokens = chatResp.Usage.PromptTokens
		outputTokens = chatResp.Usage.CompletionTokens
	}

	record := billing.BillingRecord{
		RequestID:           reqID,
		AccountID:           vk.AccountID,
		TenantID:            vk.TenantID,
		ModelAlias:          modelAlias,
		UpstreamModel:       usedModel,
		InputTokens:         inputTokens,
		OutputTokens:        outputTokens,
		TotalTokens:         actualTokens,
		LatencyMs:           int(latencyMs),
		Status:              "success",
		CreatedAt:           time.Now(),
	}
	_ = p.recorder.Record(record)
}

// genReqID 生成请求ID
func genReqID() string {
	return fmt.Sprintf("req_%d", time.Now().UnixNano())
}

// msgContents 提取消息内容
func msgContents(messages []models.Message) string {
	var parts []string
	for _, m := range messages {
		parts = append(parts, m.Content)
	}
	return strings.Join(parts, " ")
}

