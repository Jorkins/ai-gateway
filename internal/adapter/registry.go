package adapter

import (
	"errors"
	"sync"
)

// Registry 模型适配器注册表
type Registry struct {
	mu      sync.RWMutex
	adapters map[string]ModelAdapter
}

// NewRegistry 创建注册表
func NewRegistry() *Registry {
	return &Registry{
		adapters: make(map[string]ModelAdapter),
	}
}

// Register 注册适配器
func (r *Registry) Register(providerID string, adapter ModelAdapter) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[providerID] = adapter
}

// Get 获取适配器
func (r *Registry) Get(providerID string) (ModelAdapter, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.adapters[providerID]
	if !ok {
		return nil, errors.New("adapter not found: " + providerID)
	}
	return a, nil
}

// List 列出所有已注册的提供商
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.adapters))
	for k := range r.adapters {
		keys = append(keys, k)
	}
	return keys
}
