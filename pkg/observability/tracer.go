package observability

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Tracer Langfuse + Prometheus 观测
type Tracer struct {
	publicKey string
	secretKey string
	host      string
	mu        sync.Mutex
}

// Prometheus指标
var (
	reqTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "ai_gateway_requests_total", Help: "Total requests"},
		[]string{"model", "status", "tenant"},
	)
	reqLatency = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{Name: "ai_gateway_request_latency_seconds", Help: "Request latency"},
		[]string{"model"},
	)
	tokenTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "ai_gateway_tokens_total", Help: "Total tokens"},
		[]string{"model", "type"},
	)
)

// InitPrometheus 注册Prometheus指标
func InitPrometheus() {
	prometheus.MustRegister(reqTotal, reqLatency, tokenTotal)
}

// NewTracer 创建观测追踪器
func NewTracer(publicKey, secretKey, host string) *Tracer {
	return &Tracer{publicKey: publicKey, secretKey: secretKey, host: host}
}

// TraceRequest 记录请求追踪（简化版，实际应发送到Langfuse）
func (t *Tracer) TraceRequest(model, tenantID string, status string, latency float64, tokens int) {
	reqTotal.WithLabelValues(model, status, tenantID).Inc()
	reqLatency.WithLabelValues(model).Observe(latency)
	tokenTotal.WithLabelValues(model, "total").Add(float64(tokens))
}

// Handler 返回Prometheus指标处理器
func Handler() http.Handler {
	return promhttp.Handler()
}

var _ = fmt.Sprintf // 确保fmt被引用
