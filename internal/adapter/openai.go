package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"ai-gateway/pkg/models"
)

// OpenAIAdapter OpenAI兼容协议适配器
type OpenAIAdapter struct {
	*BaseAdapter
	upstreamModel string
}

// NewOpenAIAdapter 创建OpenAI适配器
func NewOpenAIAdapter() *OpenAIAdapter {
	return &OpenAIAdapter{
		BaseAdapter: NewBaseAdapter("openai", "", "", ModelCapabilities{
			SupportsStreaming:   true,
			SupportsTools:       true,
			SupportsMultimodal:  false,
			ContextWindow:       128000,
		}),
	}
}

// TransformRequest 转换请求为OpenAI格式
func (a *OpenAIAdapter) TransformRequest(ctx context.Context, req *models.ChatRequest, upstreamModel string) (*ProviderRequest, error) {
	a.upstreamModel = upstreamModel
	body, err := json.Marshal(map[string]interface{}{
		"model":       upstreamModel,
		"messages":    req.Messages,
		"max_tokens":  req.MaxTokens,
		"temperature": req.Temperature,
		"stream":      req.Stream,
		"top_p":       req.TopP,
		"stop":        req.Stop,
	})
	if err != nil {
		return nil, err
	}
	return &ProviderRequest{
		Method:  http.MethodPost,
		URL:     a.baseURL + "/v1/chat/completions",
		Headers: map[string]string{},
		Body:    body,
		Timeout: 120 * time.Second,
	}, nil
}

// Invoke 调用OpenAI兼容API
func (a *OpenAIAdapter) Invoke(ctx context.Context, req *ProviderRequest) (*ProviderResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, strings.NewReader(string(req.Body)))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := readBody(resp)
		return nil, fmt.Errorf("upstream status %d: %s", resp.StatusCode, string(body))
	}
	return &ProviderResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Body:       resp.Body,
	}, nil
}

// TransformResponse 转换响应为统一格式
func (a *OpenAIAdapter) TransformResponse(resp *ProviderResponse) (*models.ChatResponse, error) {
	body, err := readBody(resp)
	if err != nil {
		return nil, err
	}
	var chatResp models.ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return nil, err
	}
	return &chatResp, nil
}
