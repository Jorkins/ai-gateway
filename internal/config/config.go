package config

import (
	"fmt"

	"github.com/spf13/viper"
)

// FallbackStrategy 降级策略配置
type FallbackStrategy struct {
	PrimaryAlias       string   `mapstructure:"primary_alias" yaml:"primary_alias"`
	Fallbacks          []string `mapstructure:"fallbacks" yaml:"fallbacks"`
	TriggerOn          []int    `mapstructure:"trigger_on" yaml:"trigger_on"`
	MaxRetries         int      `mapstructure:"max_retries" yaml:"max_retries"`
	BackoffBase        float64  `mapstructure:"backoff_base" yaml:"backoff_base"`
	FailureThreshold   int      `mapstructure:"failure_threshold" yaml:"failure_threshold"`
	CooldownSeconds    int      `mapstructure:"cooldown_seconds" yaml:"cooldown_seconds"`
	HalfOpenMaxReq     int      `mapstructure:"half_open_max_req" yaml:"half_open_max_req"`
}

// RateLimit 限流配置
type RateLimit struct {
	Strategy       string `mapstructure:"strategy" yaml:"strategy"`
	RedisURL       string `mapstructure:"redis_url" yaml:"redis_url"`
	WindowSeconds  int    `mapstructure:"window_seconds" yaml:"window_seconds"`
}

// Concurrency 并发控制配置
type Concurrency struct {
	ModelMaxConcurrent    map[string]int `mapstructure:"model_max_concurrent" yaml:"model_max_concurrent"`
	TenantMaxConcurrent   int            `mapstructure:"tenant_max_concurrent" yaml:"tenant_max_concurrent"`
	QueueTimeoutSeconds   int            `mapstructure:"queue_timeout_seconds" yaml:"queue_timeout_seconds"`
}

// Langfuse 观测配置
type Langfuse struct {
	PublicKey string `mapstructure:"public_key" yaml:"public_key"`
	SecretKey string `mapstructure:"secret_key" yaml:"secret_key"`
	Host      string `mapstructure:"host" yaml:"host"`
}

// Config 网关总配置
type Config struct {
	ModelList       []ModelAlias      `mapstructure:"model_list" yaml:"model_list"`
	FallbackStrategy FallbackStrategy  `mapstructure:"fallback_strategy" yaml:"fallback_strategy"`
	RateLimiting    RateLimit         `mapstructure:"rate_limiting" yaml:"rate_limiting"`
	Concurrency     Concurrency       `mapstructure:"concurrency" yaml:"concurrency"`
	DatabaseURL     string            `mapstructure:"database_url" yaml:"database_url"`
	RedisURL        string            `mapstructure:"redis_url" yaml:"redis_url"`
	Langfuse        Langfuse          `mapstructure:"langfuse" yaml:"langfuse"`
	ServerPort      int               `mapstructure:"server_port" yaml:"server_port"`
	EnableMetrics   bool              `mapstructure:"enable_metrics" yaml:"enable_metrics"`
	EnableAdmin     bool              `mapstructure:"enable_admin" yaml:"enable_admin"`
}

// ModelAlias 模型别名配置
type ModelAlias struct {
	Alias             string  `mapstructure:"alias" yaml:"alias"`
	ProviderID        string  `mapstructure:"provider_id" yaml:"provider_id"`
	UpstreamModel     string  `mapstructure:"upstream_model" yaml:"upstream_model"`
	Protocol          string  `mapstructure:"protocol" yaml:"protocol"`
	InputCostPerToken float64 `mapstructure:"input_cost_per_token" yaml:"input_cost_per_token"`
	OutputCostPerToken float64 `mapstructure:"output_cost_per_token" yaml:"output_cost_per_token"`
	MaxConcurrent     int     `mapstructure:"max_concurrent" yaml:"max_concurrent"`
	FallbackAlias     string  `mapstructure:"fallback_alias" yaml:"fallback_alias"`
}

// Load 从文件加载配置
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	return &c, nil
}

// ResolveModel 根据别名查找模型配置
func (c *Config) ResolveModel(alias string) (*ModelAlias, bool) {
	for _, m := range c.ModelList {
		if m.Alias == alias {
			return &m, true
		}
	}
	return nil, false
}

// GetModelMaxConcurrent 获取模型最大并发数
func (c *Config) GetModelMaxConcurrent(alias string) int {
	if v, ok := c.Concurrency.ModelMaxConcurrent[alias]; ok {
		return v
	}
	return c.Concurrency.TenantMaxConcurrent
}

// GetFallbackChain 返回模型尝试链：[主模型, fallback1, fallback2, ...]
func (c *Config) GetFallbackChain(alias string) []string {
	chain := []string{alias}
	for _, fb := range c.FallbackStrategy.Fallbacks {
		if fb != alias {
			chain = append(chain, fb)
		}
	}
	return chain
}

// GetTriggerCodes 返回触发降级的HTTP状态码集合
func (c *Config) GetTriggerCodes() map[int]struct{} {
	codes := make(map[int]struct{})
	for _, c := range c.FallbackStrategy.TriggerOn {
		codes[c] = struct{}{}
	}
	return codes
}

// GetQueueTimeout 返回排队超时时间
func (c *Config) GetQueueTimeoutSeconds() int {
	return c.Concurrency.QueueTimeoutSeconds
}

// GetServerPort 返回监听端口
func (c *Config) GetServerPort() int {
	if c.ServerPort == 0 {
		return 8080
	}
	return c.ServerPort
}
