package ratelimit

// SKELETON: distributed (Redis-backed) limiter. See docs/real-traffic-plan.md, step 3.
//
// Why: limiter.go uses golang.org/x/time/rate per process. With two gateway replicas each
// client gets twice its limit, limits reset on restart, the token limiter (AllowN) is never
// called by the proxy, and userLimiter.lastAccess is written without holding l.mu.

import (
	"context"
	"errors"
	"time"

	"github.com/go-redis/redis/v8"
)

// ErrNotImplemented marks skeleton code that still has to be written.
var ErrNotImplemented = errors.New("not implemented")

// Limit describes one bucket: Rate units refill per Per, up to Burst.
// Use one Limit for requests (cost 1) and one for tokens (cost = estimated tokens).
type Limit struct {
	Rate  int64
	Per   time.Duration
	Burst int64
}

// Decision is the result of one Allow call. RetryAfter feeds the HTTP Retry-After header.
type Decision struct {
	Allowed    bool
	Remaining  int64
	RetryAfter time.Duration
}

// FailurePolicy says what to do when Redis is unreachable (decision D2).
type FailurePolicy int

const (
	// FailOpen allows the request (optionally through a local in-memory limiter) and counts
	// the event in a metric. Recommended for rate limits.
	FailOpen FailurePolicy = iota
	// FailClosed rejects with 503.
	FailClosed
)

// DistributedLimiter is what the proxy calls before routing.
type DistributedLimiter interface {
	// Allow atomically consumes cost units from the bucket identified by key.
	// key is "rl:{clientID}:req" or "rl:{clientID}:tok", never the raw API key.
	// A cost larger than limit.Burst can never succeed: return Allowed=false with a clear
	// reason instead of waiting forever (x/time/rate WaitN also errors when n > burst).
	Allow(ctx context.Context, key string, cost int64, limit Limit) (Decision, error)
}

// RedisLimiter implements DistributedLimiter with a single Lua script per call (decision D1).
//
// TODO(ishay):
//   - write the script (token bucket recommended: HASH {tokens, last_refill_ms}, PEXPIRE)
//   - load once with SCRIPT LOAD and call EVALSHA; handle NOSCRIPT by reloading
//   - use Redis server time (TIME) or pass client time? Decide and explain clock skew between replicas
//   - on Redis error apply policy; never return Allowed=true with a nil error silently
type RedisLimiter struct {
	rdb    *redis.Client
	policy FailurePolicy
	// local is the fallback used when policy == FailOpen and Redis is down.
	local *Limiter
}

// NewRedisLimiter wires dependencies. local may be nil.
func NewRedisLimiter(rdb *redis.Client, policy FailurePolicy, local *Limiter) *RedisLimiter {
	return &RedisLimiter{rdb: rdb, policy: policy, local: local}
}

// Allow implements DistributedLimiter. TODO(ishay).
func (l *RedisLimiter) Allow(ctx context.Context, key string, cost int64, limit Limit) (Decision, error) {
	return Decision{}, ErrNotImplemented
}
