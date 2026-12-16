package auth

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ai-gateway/pkg/models"
	"gorm.io/gorm"
)

// VirtualKey 虚拟密钥模型
type VirtualKey struct {
	KeyID               string
	KeyPrefix           string
	AccountID           string
	TenantID            string
	ModelWhitelist      []string
	MaxConcurrent       int
	DailyTokenBudget    int
	MonthlyTokenBudget  int
	DailyCostBudget     float64
	MonthlyCostBudget   float64
	Balance             float64
}

// AuthManager 虚拟密钥鉴权管理器
type AuthManager struct {
	db *gorm.DB
}

// NewAuthManager 创建鉴权管理器
func NewAuthManager(db *gorm.DB) *AuthManager {
	return &AuthManager{db: db}
}

// Authenticate 鉴权请求，返回VirtualKey或错误
func (a *AuthManager) Authenticate(r *http.Request) (*models.VirtualKey, error) {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return nil, errors.New("missing bearer token")
	}
	apiKey := strings.TrimPrefix(authHeader, "Bearer ")
	if apiKey == "" {
		return nil, errors.New("empty api key")
	}

	// 计算密钥哈希
	keyHash := sha256.Sum256([]byte(apiKey))
	hashStr := fmt.Sprintf("%x", keyHash)

	// 查询数据库
	var vk models.VirtualKey
	err := a.db.Table("virtual_keys").
		Select("key_id, key_prefix, account_id, tenant_id, model_whitelist, max_concurrent, daily_token_budget, monthly_token_budget, daily_cost_budget, monthly_cost_budget, balance").
		Where("key_hash = ? AND status = 'active'", hashStr).
		Scan(&vk).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("invalid api key")
		}
		return nil, err
	}

	// 解析JSON白名单（简化：实际应从model_whitelist字段解析）
	vk.ModelWhitelist = []string{} // 这里应解析JSON，省略

	return &vk, nil
}

// AllowsModel 检查密钥是否允许访问指定模型
func (vk *VirtualKey) AllowsModel(model string) bool {
	if len(vk.ModelWhitelist) == 0 {
		return true
	}
	for _, m := range vk.ModelWhitelist {
		if m == model {
			return true
		}
	}
	return false
}

// CheckBudget 检查预算是否充足（简化版，实际应结合Redis计数器）
func (vk *VirtualKey) CheckBudget(estimatedTokens int) bool {
	if vk.DailyTokenBudget > 0 && estimatedTokens > vk.DailyTokenBudget {
		return false
	}
	return true
}

var _ = sql.NullString{} // 确保sql包被引用
