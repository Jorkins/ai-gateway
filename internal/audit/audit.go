package audit

import (
	"encoding/json"
	"time"

	"ai-gateway/pkg/models"
	"gorm.io/gorm"
)

// AuditLogger 访问审计记录器
type AuditLogger struct {
	db *gorm.DB
}

// NewAuditLogger 创建审计记录器
func NewAuditLogger(db *gorm.DB) *AuditLogger {
	return &AuditLogger{db: db}
}

// AuditRecord 审计记录
type AuditRecord struct {
	RequestID     string    `json:"request_id"`
	TraceID       string    `json:"trace_id"`
	AccountID     string    `json:"account_id"`
	TenantID      string    `json:"tenant_id"`
	ModelAlias    string    `json:"model_alias"`
	UpstreamModel string    `json:"upstream_model"`
	ProviderID    string    `json:"provider_id"`
	InputTokens   int       `json:"input_tokens"`
	OutputTokens  int       `json:"output_tokens"`
	TotalTokens   int       `json:"total_tokens"`
	LatencyMs     int       `json:"latency_ms"`
	Status        string    `json:"status"`            // success/rate_limited/error/fallback/blocked
	RiskLevel     string    `json:"risk_level"`        // safe/low/medium/high
	GuardrailAction string   `json:"guardrail_action"`  // block/mask/warn/allow
	PIIDetected   string    `json:"pii_detected"`      // JSON: 检测到的 PII 类型
	CreatedAt     time.Time `json:"created_at"`
}

// Record 记录一条审计日志
func (a *AuditLogger) Record(record AuditRecord) error {
	return a.db.Table("llm_audit_log").Create(map[string]interface{}{
		"request_id":         record.RequestID,
		"trace_id":           record.TraceID,
		"account_id":         record.AccountID,
		"tenant_id":          record.TenantID,
		"model_alias":        record.ModelAlias,
		"upstream_model":     record.UpstreamModel,
		"provider_id":        record.ProviderID,
		"input_tokens":       record.InputTokens,
		"output_tokens":      record.OutputTokens,
		"total_tokens":       record.TotalTokens,
		"latency_ms":         record.LatencyMs,
		"status":             record.Status,
		"risk_level":         record.RiskLevel,
		"guardrail_action":   record.GuardrailAction,
		"pii_detected":       record.PIIDetected,
		"created_at":         record.CreatedAt,
	}).Error
}

// GetRecords 查询审计日志（按租户、时间范围、风险等级）
func (a *AuditLogger) GetRecords(tenantID string, startTime, endTime time.Time, riskLevel string, limit int) ([]AuditRecord, error) {
	var records []AuditRecord
	query := a.db.Table("llm_audit_log").
		Where("tenant_id = ? AND created_at >= ? AND created_at <= ?", tenantID, startTime, endTime)

	if riskLevel != "" {
		query = query.Where("risk_level = ?", riskLevel)
	}

	err := query.Order("created_at DESC").Limit(limit).Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

// MarshalPII 将 PII 检测结果序列化为 JSON
func MarshalPII(types []string, locations []string) (string, error) {
	pii := map[string]interface{}{
		"types":       types,
		"locations":   locations,
		"detected_at": time.Now().Unix(),
	}
	return json.Marshal(pii)
}