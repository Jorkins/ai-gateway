package breaker

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// CircuitState 熔断器状态
type CircuitState string

const (
	CircuitClosed   CircuitState = "closed"
	CircuitOpen     CircuitState = "open"
	CircuitHalfOpen CircuitState = "half_open"
)

// Breaker 基于Redis的分布式熔断器
type Breaker struct {
	rdb              *redis.Client
	failureThreshold int
	cooldown         time.Duration
	halfOpenMaxReq   int
	ctx              context.Context
}

// NewBreaker 创建熔断器
func NewBreaker(rdb *redis.Client, failureThreshold int, cooldown time.Duration) *Breaker {
	return &Breaker{
		rdb:              rdb,
		failureThreshold: failureThreshold,
		cooldown:         cooldown,
		halfOpenMaxReq:   3,
		ctx:              context.Background(),
	}
}

// Allow 检查熔断器是否允许请求通过
func (b *Breaker) Allow(model string) bool {
	key := fmt.Sprintf("cb:%s", model)
	state, _ := b.rdb.HGet(b.ctx, key, "state").Result()
	if state == "" {
		b.rdb.HSet(b.ctx, key, "state", "closed")
		b.rdb.HSet(b.ctx, key, "fail_count", 0)
		return true
	}
	switch CircuitState(state) {
	case CircuitOpen:
		return false
	case CircuitHalfOpen:
		// 半开状态允许少量探测请求
		count, _ := b.rdb.HGet(b.ctx, key, "half_open_count").Result()
		if count == "" {
			count = "0"
		}
		var c int
		fmt.Sscanf(count, "%d", &c)
		return c < b.halfOpenMaxReq
	default:
		return true
	}
}

// RecordSuccess 记录成功，恢复闭合状态
func (b *Breaker) RecordSuccess(model string) {
	key := fmt.Sprintf("cb:%s", model)
	b.rdb.HSet(b.ctx, key, "state", "closed")
	b.rdb.HSet(b.ctx, key, "fail_count", 0)
	b.rdb.HSet(b.ctx, key, "half_open_count", 0)
}

// RecordFailure 记录失败，达到阈值后打开熔断器
func (b *Breaker) RecordFailure(model string) {
	key := fmt.Sprintf("cb:%s", model)
	count, _ := b.rdb.HIncrBy(b.ctx, key, "fail_count", 1).Result()
	if count >= int64(b.failureThreshold) {
		b.rdb.HSet(b.ctx, key, "state", "open")
		b.rdb.HSet(b.ctx, key, "last_fail_time", time.Now().Unix())
	}
}

// HalfOpenAttempt 记录半开状态下的一次尝试
func (b *Breaker) HalfOpenAttempt(model string, success bool) {
	key := fmt.Sprintf("cb:%s", model)
	if success {
		b.rdb.HSet(b.ctx, key, "state", "closed")
		b.rdb.HSet(b.ctx, key, "fail_count", 0)
		b.rdb.HSet(b.ctx, key, "half_open_count", 0)
	} else {
		b.rdb.HIncrBy(b.ctx, key, "half_open_count", 1)
		b.rdb.HSet(b.ctx, key, "state", "open")
		b.rdb.HSet(b.ctx, key, "last_fail_time", time.Now().Unix())
	}
}

// GetState 获取当前熔断器状态
func (b *Breaker) GetState(model string) CircuitState {
	key := fmt.Sprintf("cb:%s", model)
	state, _ := b.rdb.HGet(b.ctx, key, "state").Result()
	return CircuitState(state)
}
