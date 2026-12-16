package concurrency

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const acquireScript = `
local key = KEYS[1]
local maxc = tonumber(ARGV[1])
local cur = tonumber(redis.call('GET', key) or '0')
if cur >= maxc then return 0 end
redis.call('INCR', key)
redis.call('EXPIRE', key, 300)
return 1
`

// Controller 基于Redis的分布式并发控制器
type Controller struct {
	rdb *redis.Client
	ctx context.Context
}

// NewController 创建并发控制器
func NewController(rdb *redis.Client) *Controller {
	return &Controller{
		rdb: rdb,
		ctx: context.Background(),
	}
}

// Acquire 尝试获取并发名额，超时后返回false
func (c *Controller) Acquire(dimension, identifier string, maxConcurrent int, timeout time.Duration) bool {
	key := fmt.Sprintf("cc:%s:%s", dimension, identifier)

	// 快速路径：Redis原子计数
	ok, _ := c.rdb.Eval(c.ctx, acquireScript, []string{key}, maxConcurrent).Result()
	if ok == int64(1) {
		return true
	}

	// 慢路径：短时排队等待释放
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		ok, _ = c.rdb.Eval(c.ctx, acquireScript, []string{key}, maxConcurrent).Result()
		if ok == int64(1) {
			return true
		}
	}
	return false
}

// Release 释放并发名额
func (c *Controller) Release(dimension, identifier string) {
	key := fmt.Sprintf("cc:%s:%s", dimension, identifier)
	c.rdb.Decr(c.ctx, key)
}

// GetCurrentConcurrent 获取当前并发数
func (c *Controller) GetCurrentConcurrent(dimension, identifier string) int {
	key := fmt.Sprintf("cc:%s:%s", dimension, identifier)
	val, err := c.rdb.Get(c.ctx, key).Result()
	if err != nil {
		return 0
	}
	var n int
	fmt.Sscanf(val, "%d", &n)
	return n
}
