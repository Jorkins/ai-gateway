package web

import (
	"encoding/json"
	"net/http"

	"ai-gateway/internal/config"
	"ai-gateway/internal/proxy"
	"ai-gateway/pkg/observability"
)

// Engine Web 引擎（管理后台 + 指标）
type Engine struct {
	cfg  *config.Config
	pxy  *proxy.Proxy
	mux  *http.ServeMux
}

// NewEngine 创建 Web 引擎
func NewEngine(cfg *config.Config, pxy *proxy.Proxy) *Engine {
	e := &Engine{cfg: cfg, pxy: pxy, mux: http.NewServeMux()}
	e.registerRoutes()
	return e
}

func (e *Engine) registerRoutes() {
	e.mux.HandleFunc("/health", e.healthHandler)
	e.mux.HandleFunc("/v1/chat/completions", e.pxy.HandleChatCompletions)
	e.mux.HandleFunc("/v1/chat/completions/stream", e.pxy.HandleChatCompletionsStream)
	e.mux.HandleFunc("/v1/models", e.listModelsHandler)
	if e.cfg.EnableAdmin {
		e.mux.HandleFunc("/admin/", e.adminHandler)
		e.mux.HandleFunc("/admin/models", e.listModelsHandler)
		e.mux.HandleFunc("/admin/stats", e.statsHandler)
		e.mux.HandleFunc("/admin/audit", e.auditHandler)
	}
	if e.cfg.EnableMetrics {
		e.mux.Handle("/metrics", observability.Handler())
	}
}

func (e *Engine) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func (e *Engine) listModelsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"data":[{"id":"enterprise-gpt-4o","object":"model"},{"id":"enterprise-gpt-4o-fallback","object":"model"},{"id":"enterprise-light","object":"model"}]}`))
}

func (e *Engine) statsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"requests_total":0,"tokens_total":0,"errors_total":0}`))
}

func (e *Engine) auditHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"audit_logs":[]}`))
}

func (e *Engine) adminHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(`<html><body><h1>AI Gateway Admin</h1><p>管理后台 - 模型、密钥、账单、审计</p></body></html>`))
}

// ServeHTTP 实现 http.Handler
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	e.mux.ServeHTTP(w, r)
}