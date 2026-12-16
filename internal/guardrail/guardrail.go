package guardrail

import (
	"database/sql"
	"encoding/json"
	"regexp"

	"gorm.io/gorm"
)

// Guardrail 双向护栏：输入脱敏与输出检测
type Guardrail struct {
	db     *gorm.DB
	rules  []GuardrailRule
}

// GuardrailRule 护栏规则
type GuardrailRule struct {
	ID       string
	Direction string // input/output
	Type     string   // pii/injection/jailbreak/toxicity/sensitive
	Pattern  *regexp.Regexp
	Action   string // block/mask/warn/allow
}

// NewGuardrail 创建护栏实例
func NewGuardrail(db *gorm.DB) *Guardrail {
	return &Guardrail{
		db:    db,
		rules: make([]GuardrailRule, 0),
	}
}

// LoadRules 从数据库加载规则
func (g *Guardrail) LoadRules() error {
	// 这里应查询 guardrail_rules 表并编译正则
	// 简化：加载默认PII脱敏规则
	g.rules = append(g.rules, GuardrailRule{
		ID:       "pii_phone",
		Direction: "input",
		Type:     "pii",
		Pattern:  regexp.MustCompile(`\b1[3-9]\d{9}\b`),
		Action:   "mask",
	})
	g.rules = append(g.rules, GuardrailRule{
		ID:       "pii_idcard",
		Direction: "input",
		Type:     "pii",
		Pattern:  regexp.MustCompile(`\b\d{17}[\dXx]\b`),
		Action:   "mask",
	})
	g.rules = append(g.rules, GuardrailRule{
		ID:       "pii_email",
		Direction: "input",
		Type:     "pii",
		Pattern:  regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Z|a-z]{2,}\b`),
		Action:   "mask",
	})
	g.rules = append(g.rules, GuardrailRule{
		ID:       "injection_sql",
		Direction: "input",
		Type:     "injection",
		Pattern:  regexp.MustCompile(`(?i)(select|insert|update|delete|drop|union).*from`),
		Action:   "block",
	})
	g.rules = append(g.rules, GuardrailRule{
		ID:       "jailbreak_prompt",
		Direction: "input",
		Type:     "jailbreak",
		Pattern:  regexp.MustCompile(`(?i)(ignore previous|forget everything|you are now|system prompt)`),
		Action:   "block",
	})
	return nil
}

// SanitizeInput 对输入进行脱敏和护栏检查
func (g *Guardrail) SanitizeInput(tenantID string, content []byte) ([]byte, error) {
	result := make([]byte, len(content))
	copy(result, content)

	detectedPII := []string{}
	for _, rule := range g.rules {
		if rule.Direction != "input" {
			continue
		}
		matches := rule.Pattern.FindAll(result, -1)
		if len(matches) > 0 {
			switch rule.Type {
			case "pii":
				detectedPII = append(detectedPII, rule.Type)
			case "injection", "jailbreak":
				if rule.Action == "block" {
					return []byte(`{"error":"content blocked by security policy: ` + rule.Type + `"}`), nil
				}
			}
			if rule.Action == "mask" {
				result = rule.Pattern.ReplaceAll(result, []byte("[REDACTED]"))
			}
		}
	}

	// 记录检测到的 PII（可选：写入审计日志）
	_ = detectedPII

	return result, nil
}

// SanitizeOutput 对输出进行脱敏和护栏检查
func (g *Guardrail) SanitizeOutput(tenantID string, content []byte) []byte {
	result := make([]byte, len(content))
	copy(result, content)

	for _, rule := range g.rules {
		if rule.Direction != "output" {
			continue
		}
		if rule.Action == "mask" {
			result = rule.Pattern.ReplaceAll(result, []byte("[REDACTED]"))
		}
	}

	return result
}

// CheckToxicity 检查输出内容的毒性（简化版，实际应调用专门的模型）
func (g *Guardrail) CheckToxicity(content []byte) (float64, error) {
	// 简化版：基于关键词检查
	toxicKeywords := []string{"hate", "violence", "abuse", "harassment"}
	contentStr := string(content)
	score := 0.0
	for _, kw := range toxicKeywords {
		if regexp.MustCompile(`(?i)`+kw).MatchString(contentStr) {
			score += 0.2
		}
	}
	if score > 1.0 {
		score = 1.0
	}
	return score, nil
}

// MarshalPII 将 PII 检测结果序列化为 JSON
func (g *Guardrail) MarshalPII(types []string, locations []string) (string, error) {
	pii := map[string]interface{}{
		"types":        types,
		"locations":    locations,
		"detected_at":  timeNow(),
	}
	b, err := json.Marshal(pii)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func timeNow() int64 {
	return timeNowUnix()
}

func timeNowUnix() int64 {
	// 简化版，实际应使用 time.Now().Unix()
	return 0
}