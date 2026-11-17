package ratelimit

import "testing"

// Guarantees for step 3. Redis-backed tests skip when REDIS_ADDRESS is unset.

func TestRedisLimiter_AllowsBurstThenRejects(t *testing.T) {
	t.Skip("TODO: Burst=5, Rate=1/s: 5 calls allowed, 6th rejected with RetryAfter ~1s")
}

func TestRedisLimiter_RefillsOverTime(t *testing.T) {
	t.Skip("TODO: after waiting one refill interval, exactly one more call is allowed")
}

func TestRedisLimiter_ConcurrentCallsAllowExactlyBurst(t *testing.T) {
	t.Skip("TODO: 500 goroutines call Allow at once on an empty-rate bucket with Burst=50; exactly 50 allowed")
}

func TestRedisLimiter_TwoInstancesShareOneBucket(t *testing.T) {
	t.Skip("TODO: two RedisLimiter values on the same Redis; combined allowed == Burst, not 2x Burst")
}

func TestRedisLimiter_CostAboveBurstIsRejectedNotBlocked(t *testing.T) {
	t.Skip("TODO: cost > Burst returns Allowed=false immediately")
}

func TestRedisLimiter_FailOpenWhenRedisDown(t *testing.T) {
	t.Skip("TODO: with an unreachable Redis and FailOpen, requests are decided by the local limiter")
}

func TestRedisLimiter_FailClosedWhenRedisDown(t *testing.T) {
	t.Skip("TODO: with an unreachable Redis and FailClosed, Allow returns an error and Allowed=false")
}

func TestLimiter_LastAccessWriteIsRaceFree(t *testing.T) {
	t.Skip("TODO: regression for limiter.go getLimiter writing lastAccess without the lock; run with -race")
}

func TestHandler_RateLimitedRequestGets429WithRetryAfter(t *testing.T) {
	t.Skip("TODO: HTTP-level: 429, Retry-After header in whole seconds, OpenAI-style error body")
}
