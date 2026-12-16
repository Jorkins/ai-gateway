package semantic_cache

import (
	"ai-gateway/pkg/models"
	"github.com/redis/go-redis/v9"
)

// SemanticCache 语义缓存：基于Embedding向量相似度命中
type SemanticCache struct {
	rdb *redis.Client
	vec Vectorizer // 向量化器接口，可外部注入
}

// Vectorizer 向量化器接口
type Vectorizer interface {
	Embed(text string) ([]float32, error)
}

// NewSemanticCache 创建语义缓存
func NewSemanticCache(rdb *redis.Client, vec Vectorizer) *SemanticCache {
	return &SemanticCache{rdb: rdb, vec: vec}
}

// Get 尝试从语义缓存命中
func (c *SemanticCache) Get(ctx interface {
	Deadline() (interface{}, bool); Done() <-chan struct{}; Err() error; Value(key any) any
}, tenantID string, req models.ChatRequest) ([]byte, bool) {
	if c.vec == nil {
		return nil, false
	}
	// 实际应将请求向量化，在向量数据库中检索相似请求
	// 此处返回false表示未命中，继续走模型调用
	return nil, false
}

// Put 将响应写入语义缓存
func (c *SemanticCache) Put(ctx interface {
	Deadline() (interface{}, bool); Done() <-chan struct{}; Err() error; Value(key any) any
}, tenantID string, req models.ChatRequest, resp []byte) {
	if c.vec == nil {
		return
	}
	// 实际应向量化请求并写入向量数据库
}
