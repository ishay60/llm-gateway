package ratelimit

import (
	"context"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter provides rate limiting functionality per user/org
type Limiter struct {
	mu             sync.RWMutex
	limiters       map[string]*userLimiter
	requestLimit   rate.Limit
	tokenLimit     rate.Limit
	burstSize      int
	cleanupTicker  *time.Ticker
	done           chan struct{}
}

type userLimiter struct {
	requestLimiter *rate.Limiter
	tokenLimiter   *rate.Limiter
	lastAccess     time.Time
}

// Config holds rate limiter configuration
type Config struct {
	RequestsPerMinute int
	TokensPerMinute   int
	BurstSize         int
	CleanupInterval   time.Duration
}

// NewLimiter creates a new rate limiter
func NewLimiter(cfg Config) *Limiter {
	if cfg.RequestsPerMinute == 0 {
		cfg.RequestsPerMinute = 60
	}
	if cfg.TokensPerMinute == 0 {
		cfg.TokensPerMinute = 100000
	}
	if cfg.BurstSize == 0 {
		cfg.BurstSize = 10
	}
	if cfg.CleanupInterval == 0 {
		cfg.CleanupInterval = 5 * time.Minute
	}

	l := &Limiter{
		limiters:     make(map[string]*userLimiter),
		requestLimit: rate.Limit(float64(cfg.RequestsPerMinute) / 60.0),
		tokenLimit:   rate.Limit(float64(cfg.TokensPerMinute) / 60.0),
		burstSize:    cfg.BurstSize,
		done:         make(chan struct{}),
	}

	// Start cleanup goroutine
	l.cleanupTicker = time.NewTicker(cfg.CleanupInterval)
	go l.cleanup()

	return l
}

// Allow checks if a request is allowed for the given key
func (l *Limiter) Allow(key string) bool {
	limiter := l.getLimiter(key)
	return limiter.requestLimiter.Allow()
}

// AllowN checks if N tokens worth of request is allowed
func (l *Limiter) AllowN(key string, tokens int) bool {
	limiter := l.getLimiter(key)
	return limiter.tokenLimiter.AllowN(time.Now(), tokens)
}

// Wait blocks until the request is allowed or context is canceled
func (l *Limiter) Wait(ctx context.Context, key string) error {
	limiter := l.getLimiter(key)
	return limiter.requestLimiter.Wait(ctx)
}

// WaitN blocks until N tokens worth of request is allowed
func (l *Limiter) WaitN(ctx context.Context, key string, tokens int) error {
	limiter := l.getLimiter(key)
	return limiter.tokenLimiter.WaitN(ctx, tokens)
}

// Reserve reserves a spot for a request
func (l *Limiter) Reserve(key string) *rate.Reservation {
	limiter := l.getLimiter(key)
	return limiter.requestLimiter.Reserve()
}

// ReserveN reserves N tokens
func (l *Limiter) ReserveN(key string, tokens int) *rate.Reservation {
	limiter := l.getLimiter(key)
	return limiter.tokenLimiter.ReserveN(time.Now(), tokens)
}

// GetStats returns rate limit stats for a key
func (l *Limiter) GetStats(key string) LimitStats {
	l.mu.RLock()
	limiter, exists := l.limiters[key]
	l.mu.RUnlock()

	if !exists {
		return LimitStats{
			RequestsRemaining: l.burstSize,
			TokensRemaining:   l.burstSize * 1000,
		}
	}

	return LimitStats{
		RequestsRemaining: int(limiter.requestLimiter.Tokens()),
		TokensRemaining:   int(limiter.tokenLimiter.Tokens()),
	}
}

// LimitStats holds rate limit statistics
type LimitStats struct {
	RequestsRemaining int
	TokensRemaining   int
}

func (l *Limiter) getLimiter(key string) *userLimiter {
	l.mu.RLock()
	limiter, exists := l.limiters[key]
	l.mu.RUnlock()

	if exists {
		limiter.lastAccess = time.Now()
		return limiter
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	// Double check
	if limiter, exists = l.limiters[key]; exists {
		limiter.lastAccess = time.Now()
		return limiter
	}

	limiter = &userLimiter{
		requestLimiter: rate.NewLimiter(l.requestLimit, l.burstSize),
		tokenLimiter:   rate.NewLimiter(l.tokenLimit, l.burstSize*1000),
		lastAccess:     time.Now(),
	}
	l.limiters[key] = limiter

	return limiter
}

func (l *Limiter) cleanup() {
	for {
		select {
		case <-l.cleanupTicker.C:
			l.doCleanup()
		case <-l.done:
			return
		}
	}
}

func (l *Limiter) doCleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()

	threshold := time.Now().Add(-10 * time.Minute)
	for key, limiter := range l.limiters {
		if limiter.lastAccess.Before(threshold) {
			delete(l.limiters, key)
		}
	}
}

// Stop stops the rate limiter cleanup goroutine
func (l *Limiter) Stop() {
	close(l.done)
	l.cleanupTicker.Stop()
}

// SetLimit updates the rate limit for a specific key
func (l *Limiter) SetLimit(key string, requestsPerMinute, tokensPerMinute int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	limiter, exists := l.limiters[key]
	if !exists {
		limiter = &userLimiter{
			requestLimiter: rate.NewLimiter(rate.Limit(float64(requestsPerMinute)/60.0), l.burstSize),
			tokenLimiter:   rate.NewLimiter(rate.Limit(float64(tokensPerMinute)/60.0), l.burstSize*1000),
			lastAccess:     time.Now(),
		}
		l.limiters[key] = limiter
	} else {
		limiter.requestLimiter.SetLimit(rate.Limit(float64(requestsPerMinute) / 60.0))
		limiter.tokenLimiter.SetLimit(rate.Limit(float64(tokensPerMinute) / 60.0))
	}
}
