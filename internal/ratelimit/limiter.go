package ratelimit

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const preDeductScript = `
local key = KEYS[1]
local estimated = tonumber(ARGV[1])
local maxBudget = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
local cur = tonumber(redis.call('GET', key) or '0')
if cur + estimated > maxBudget then return 0 end
redis.call('INCRBYFLOAT', key, estimated)
redis.call('EXPIRE', key, ttl)
return 1
`

const postSettleScript = `
local key = KEYS[1]
local actual = tonumber(ARGV[1])
local estimated = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])
redis.call('INCRBYFLOAT', key, -estimated)
redis.call('INCRBYFLOAT', key, actual)
redis.call('EXPIRE', key, ttl)
return 1
`

// TokenLimiter 基于Redis Lua的原子Token预扣限流器
type TokenLimiter struct {
	rdb *redis.Client
	ctx context.Context
}

// NewTokenLimiter 创建限流器
func NewTokenLimiter(rdb *redis.Client) *TokenLimiter {
	return &TokenLimiter{
		rdb: rdb,
		ctx: context.Background(),
	}
}

// PreDeduct 准入时原子预扣Token，返回true表示允许通过
func (l *TokenLimiter) PreDeduct(keyID, model string, estimatedTokens, maxBudget int) bool {
	key := fmt.Sprintf("rl:tokens:%s:%s", keyID, model)
	res, err := l.rdb.Eval(l.ctx, preDeductScript, []string{key}, estimatedTokens, maxBudget, 3600).Result()
	if err != nil {
		return false
	}
	return res == int64(1)
}

// PostSettle 响应后按实际Token结算，释放多余预留
func (l *TokenLimiter) PostSettle(keyID, model string, estimatedTokens, actualTokens int) {
	key := fmt.Sprintf("rl:tokens:%s:%s", keyID, model)
	l.rdb.Eval(l.ctx, postSettleScript, []string{key}, actualTokens, estimatedTokens, 3600)
}

// GetRemaining 获取当前窗口剩余预算（基于已预扣值）
func (l *TokenLimiter) GetRemaining(keyID, model string) int {
	key := fmt.Sprintf("rl:tokens:%s:%s", keyID, model)
	val, err := l.rdb.Get(l.ctx, key).Result()
	if err != nil {
		return 0
	}
	var f float64
	fmt.Sscanf(val, "%f", &f)
	return int(f)
}
