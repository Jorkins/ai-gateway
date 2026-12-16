package models

import "time"

// ChatRequest 统一的OpenAI兼容聊天请求
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
	Stream      bool      `json:"stream"`
	TopP        float64   `json:"top_p"`
	Stop        []string  `json:"stop"`
}

// Message 聊天消息
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Usage Token使用量
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatResponse 统一的聊天响应
type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   *Usage   `json:"usage,omitempty"`
}

// Choice 单个选择
type Choice struct {
	Index   int     `json:"index"`
	Message Message `json:"message"`
	Finish  string  `json:"finish_reason"`
}

// BillingRecord 计费记录
type BillingRecord struct {
	RequestID          string
	TraceID            string
	AccountID          string
	TenantID           string
	ModelAlias         string
	UpstreamModel      string
	ProviderID         string
	InputTokens        int
	OutputTokens       int
	TotalTokens        int
	EstimatedInputCost  float64
	EstimatedOutputCost float64
	EstimatedTotalCost  float64
	LatencyMs          int
	TTFTMs             int
	Status             string
	CacheHit           bool
	CreatedAt          time.Time
}

// VirtualKey 虚拟密钥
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

// CircuitState 熔断器状态
type CircuitState string

const (
	CircuitClosed   CircuitState = "closed"
	CircuitOpen     CircuitState = "open"
	CircuitHalfOpen CircuitState = "half_open"
)
