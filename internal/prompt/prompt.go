package prompt

import (
	"database/sql"
	"strings"

	"gorm.io/gorm"
)

// PromptTemplate Prompt 模板模型
type PromptTemplate struct {
	ID          string         `json:"id" gorm:"column:id;primaryKey"`
	TenantID    string         `json:"tenant_id" gorm:"column:tenant_id"`
	Name        string         `json:"name" gorm:"column:name"`
	Category    string         `json:"category" gorm:"column:category"`
	Content     string         `json:"content" gorm:"column:content"`
	Variables   string         `json:"variables" gorm:"column:variables"` // JSON 数组
	Version     string         `json:"version" gorm:"column:version"`
	IsActive    bool           `json:"is_active" gorm:"column:is_active"`
	CreatedBy   string         `json:"created_by" gorm:"column:created_by"`
	CreatedAt   string         `json:"created_at" gorm:"column:created_at"`
	UpdatedAt   string         `json:"updated_at" gorm:"column:updated_at"`
}

// PromptManager Prompt 管理器
type PromptManager struct {
	db *gorm.DB
}

// NewPromptManager 创建 Prompt 管理器
func NewPromptManager(db *gorm.DB) *PromptManager {
	return &PromptManager{db: db}
}

// GetTemplate 获取模板并渲染变量
func (pm *PromptManager) GetTemplate(tenantID, name string, vars map[string]string) (string, error) {
	var tmpl PromptTemplate
	err := pm.db.Table("prompt_templates").
		Where("tenant_id = ? AND name = ? AND is_active = 1", tenantID, name).
		Order("version DESC").
		First(&tmpl).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", err
		}
		return "", err
	}

	// 变量替换
	content := tmpl.Content
	for k, v := range vars {
		content = strings.ReplaceAll(content, "{{"+k+"}}", v)
	}

	return content, nil
}

// ListTemplates 列出租户的所有模板
func (pm *PromptManager) ListTemplates(tenantID string) ([]PromptTemplate, error) {
	var templates []PromptTemplate
	err := pm.db.Table("prompt_templates").
		Where("tenant_id = ? AND is_active = 1", tenantID).
		Order("category, name").
		Find(&templates).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}
	return templates, nil
}

// CreateTemplate 创建模板
func (pm *PromptManager) CreateTemplate(tmpl *PromptTemplate) error {
	return pm.db.Table("prompt_templates").Create(tmpl).Error
}

// UpdateTemplate 更新模板
func (pm *PromptManager) UpdateTemplate(id string, tmpl *PromptTemplate) error {
	return pm.db.Table("prompt_templates").
		Where("id = ?", id).
		Updates(tmpl).Error
}

// DeleteTemplate 删除模板（逻辑删除）
func (pm *PromptManager) DeleteTemplate(id string) error {
	return pm.db.Table("prompt_templates").
		Where("id = ?", id).
		Update("is_active", 0).Error
}

// 确保 sql 包被引用
var _ = sql.NullString{}