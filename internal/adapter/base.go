package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ai-gateway/pkg/models"
)

// ProviderRequest 供应商原生请求
type ProviderRequest struct {
	Method      string
	URL         string
	Headers     map[string]string
	Body        []byte
	Timeout     time.Duration
}

// ProviderResponse 供应商原生响应
type ProviderResponse struct {
	StatusCode int
	Header     http.Header
	Body       io.ReadCloser
}

// ModelAdapter 模型适配器接口
type ModelAdapter interface {
	// Name 返回适配器名称
	Name() string
	// TransformRequest 统一请求转换为供应商原生请求
	TransformRequest(ctx context.Context, req *models.ChatRequest, upstreamModel string) (*ProviderRequest, error)
	// Invoke 调用上游模型
	Invoke(ctx context.Context, req *ProviderRequest) (*ProviderResponse, error)
	// TransformResponse 供应商响应转换为统一格式
	TransformResponse(resp *ProviderResponse) (*models.ChatResponse, error)
	// MapError 映射供应商错误为网关错误
	MapError(err error) error
	// Capabilities 返回模型能力
	Capabilities() *ModelCapabilities
}

// ModelCapabilities 模型能力声明
type ModelCapabilities struct {
	SupportsStreaming   bool
	SupportsTools       bool
	SupportsMultimodal  bool
	ContextWindow       int
}

// BaseAdapter 基础适配器，提供HTTP客户端
type BaseAdapter struct {
	name     string
	baseURL  string
	apiKey   string
	client   *http.Client
	caps     ModelCapabilities
}

// NewBaseAdapter 创建基础适配器
func NewBaseAdapter(name, baseURL, apiKey string, caps ModelCapabilities) *BaseAdapter {
	return &BaseAdapter{
		name:     name,
		baseURL:  baseURL,
		apiKey:   apiKey,
		client:   &http.Client{Timeout: 120 * time.Second},
		caps:     caps,
	}
}

func (a *BaseAdapter) Name() string { return a.name }
func (a *BaseAdapter) Capabilities() *ModelCapabilities { return &a.caps }

func (a *BaseAdapter) doRequest(method, url string, headers map[string]string, body []byte) (*http.Response, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return a.client.Do(req)
}

// MapError 默认错误映射
func (a *BaseAdapter) MapError(err error) error {
	return err
}

// readBody 读取响应体并关闭
func readBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// MapHTTPStatus 将供应商HTTP状态码映射为标准错误
func MapHTTPStatus(statusCode int) error {
	switch statusCode {
	case 429:
		return fmt.Errorf("rate limited: %d", statusCode)
	case 401, 403:
		return fmt.Errorf("authentication failed: %d", statusCode)
	case 400:
		return fmt.Errorf("bad request: %d", statusCode)
	case 404:
		return fmt.Errorf("model not found: %d", statusCode)
	case 500, 502, 503, 504:
		return fmt.Errorf("upstream error: %d", statusCode)
	default:
		if statusCode >= 200 && statusCode < 300 {
			return nil
		}
		return fmt.Errorf("unexpected status: %d", statusCode)
	}
}

var _ = json.Unmarshal // 确保json包被引用
