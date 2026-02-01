//go:build integration
// +build integration

package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ishaymac/llm-gateway/internal/ratelimit"
)

func TestRateLimiter(t *testing.T) {
	limiter := ratelimit.NewLimiter(ratelimit.Config{
		RequestsPerMinute: 60,
		TokensPerMinute:   100000,
		BurstSize:         5,
		CleanupInterval:   1 * time.Minute,
	})
	defer limiter.Stop()

	userID := "test-user"

	// Should allow initial burst
	for i := 0; i < 5; i++ {
		assert.True(t, limiter.Allow(userID), "request %d should be allowed", i)
	}

	// Sixth request should be rate limited (burst exceeded)
	assert.False(t, limiter.Allow(userID), "request after burst should be rate limited")
}

func TestRateLimiterTokenBucket(t *testing.T) {
	limiter := ratelimit.NewLimiter(ratelimit.Config{
		RequestsPerMinute: 60,
		TokensPerMinute:   1000,
		BurstSize:         10,
		CleanupInterval:   1 * time.Minute,
	})
	defer limiter.Stop()

	userID := "test-user"

	// Should allow tokens within burst
	assert.True(t, limiter.AllowN(userID, 5000), "5000 tokens should be allowed")
	assert.True(t, limiter.AllowN(userID, 4000), "4000 more tokens should be allowed")

	// Should rate limit when tokens exceeded
	assert.False(t, limiter.AllowN(userID, 5000), "5000 more tokens should be rate limited")
}

func TestRateLimiterGetStats(t *testing.T) {
	limiter := ratelimit.NewLimiter(ratelimit.Config{
		RequestsPerMinute: 60,
		TokensPerMinute:   100000,
		BurstSize:         10,
		CleanupInterval:   1 * time.Minute,
	})
	defer limiter.Stop()

	userID := "test-user"

	// Use some requests
	limiter.Allow(userID)
	limiter.Allow(userID)

	stats := limiter.GetStats(userID)
	assert.True(t, stats.RequestsRemaining >= 0)
	assert.True(t, stats.TokensRemaining >= 0)
}

func TestRateLimiterSetLimit(t *testing.T) {
	limiter := ratelimit.NewLimiter(ratelimit.Config{
		RequestsPerMinute: 60,
		TokensPerMinute:   100000,
		BurstSize:         10,
		CleanupInterval:   1 * time.Minute,
	})
	defer limiter.Stop()

	userID := "premium-user"

	// Set higher limits for this user
	limiter.SetLimit(userID, 120, 200000)

	// User should have higher limits
	stats := limiter.GetStats(userID)
	assert.True(t, stats.RequestsRemaining > 0)
}
