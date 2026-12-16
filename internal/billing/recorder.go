package billing

import (
	"ai-gateway/pkg/models"
	"gorm.io/gorm"
)

// Recorder 账单记录器
type Recorder struct {
	db *gorm.DB
}

// NewRecorder 创建账单记录器
func NewRecorder(db *gorm.DB) *Recorder {
	return &Recorder{db: db}
}

// Record 记录一条账单记录
func (r *Recorder) Record(record models.BillingRecord) error {
	return r.db.Table("llm_billing").Create(map[string]interface{}{
		"request_id":           record.RequestID,
		"trace_id":           record.TraceID,
		"account_id":         record.AccountID,
		"tenant_id":          record.TenantID,
		"model_alias":        record.ModelAlias,
		"upstream_model":     record.UpstreamModel,
		"provider_id":        record.ProviderID,
		"input_tokens":       record.InputTokens,
		"output_tokens":      record.OutputTokens,
		"total_tokens":       record.TotalTokens,
		"estimated_input_cost": record.EstimatedInputCost,
		"estimated_output_cost": record.EstimatedOutputCost,
		"estimated_total_cost": record.EstimatedTotalCost,
		"latency_ms":         record.LatencyMs,
		"ttft_ms":            record.TTFTMs,
		"status":             record.Status,
		"cache_hit":          record.CacheHit,
		"created_at":         record.CreatedAt,
	}).Error
}

// CostCalculator 成本计算器
type CostCalculator struct {
	db *gorm.DB
}

// NewCostCalculator 创建成本计算器
func NewCostCalculator(db *gorm.DB) *CostCalculator {
	return &CostCalculator{db: db}
}

// CalculateCost 根据模型别名和 Token 数计算成本
func (c *CostCalculator) CalculateCost(modelAlias string, inputTokens, outputTokens int) (inputCost, outputCost, totalCost float64, err error) {
	var inCostPerToken, outCostPerToken float64
	err = c.db.Table("model_catalog").
		Where("alias = ? AND is_active = 1", modelAlias).
		Select("input_cost_per_token, output_cost_per_token").
		Scan(&struct {
			InputCost  float64
			OutputCost float64
		}{InputCost: &inCostPerToken, OutputCost: &outCostPerToken}).Error
	if err != nil {
		return 0, 0, 0, err
	}

	inputCost = float64(inputTokens) * inCostPerToken
	outputCost = float64(outputTokens) * outCostPerToken
	totalCost = inputCost + outputCost
	return inputCost, outputCost, totalCost, nil
}

// GetTenantSpend 获取租户在指定时间范围内的总消耗
func (c *CostCalculator) GetTenantSpend(tenantID string, startTime, endTime string) (float64, int, error) {
	var totalCost float64
	var totalTokens int
	err := c.db.Table("llm_billing").
		Where("tenant_id = ? AND created_at >= ? AND created_at <= ?", tenantID, startTime, endTime).
		Select("COALESCE(SUM(estimated_total_cost), 0), COALESCE(SUM(total_tokens), 0)").
		Scan(&struct {
			TotalCost   float64
			TotalTokens int
		}{TotalCost: &totalCost, TotalTokens: &totalTokens}).Error
	if err != nil {
		return 0, 0, err
	}
	return totalCost, totalTokens, nil
}

// GetModelSpend 获取模型在指定时间范围内的总消耗
func (c *CostCalculator) GetModelSpend(modelAlias string, startTime, endTime string) (float64, int, error) {
	var totalCost float64
	var totalTokens int
	err := c.db.Table("llm_billing").
		Where("model_alias = ? AND created_at >= ? AND created_at <= ?", modelAlias, startTime, endTime).
		Select("COALESCE(SUM(estimated_total_cost), 0), COALESCE(SUM(total_tokens), 0)").
		Scan(&struct {
			TotalCost   float64
			TotalTokens int
		}{TotalCost: &totalCost, TotalTokens: &totalTokens}).Error
	if err != nil {
		return 0, 0, err
	}
	return totalCost, totalTokens, nil
}

// CheckQuota 检查租户配额是否超限
func (c *CostCalculator) CheckQuota(tenantID string, dailyTokenBudget, monthlyTokenBudget int, dailyCostBudget, monthlyCostBudget float64) (bool, string) {
	// 这里应查询 Redis 中的实时计数器，简化版返回 true
	// 实际应结合 Redis 计数器进行实时检查
	return true, ""
}