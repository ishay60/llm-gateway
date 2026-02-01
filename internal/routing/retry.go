package routing

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"time"

	"github.com/ishaymac/llm-gateway/internal/providers"
)

// RetryConfig holds retry configuration
type RetryConfig struct {
	MaxRetries      int
	InitialBackoff  time.Duration
	MaxBackoff      time.Duration
	BackoffFactor   float64
	Jitter          float64 // Random jitter factor (0-1)
}

// DefaultRetryConfig returns default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:     3,
		InitialBackoff: 500 * time.Millisecond,
		MaxBackoff:     30 * time.Second,
		BackoffFactor:  2.0,
		Jitter:         0.1,
	}
}

// Retrier handles retry logic with exponential backoff
type Retrier struct {
	config RetryConfig
}

// NewRetrier creates a new retrier
func NewRetrier(cfg RetryConfig) *Retrier {
	if cfg.MaxRetries == 0 {
		cfg = DefaultRetryConfig()
	}
	return &Retrier{config: cfg}
}

// Do executes a function with retry logic
func (r *Retrier) Do(ctx context.Context, fn func() error) error {
	var lastErr error

	for attempt := 0; attempt <= r.config.MaxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if error is retryable
		if !r.isRetryable(err) {
			return err
		}

		// Check if we've exhausted retries
		if attempt == r.config.MaxRetries {
			break
		}

		// Calculate backoff
		backoff := r.calculateBackoff(attempt)

		// Wait with context
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
			// Continue to next attempt
		}
	}

	return lastErr
}

// DoWithResult executes a function that returns a result with retry logic
func (r *Retrier) DoWithResult(ctx context.Context, fn func() (*providers.ChatCompletionResponse, error)) (*providers.ChatCompletionResponse, error) {
	var lastErr error
	var result *providers.ChatCompletionResponse

	for attempt := 0; attempt <= r.config.MaxRetries; attempt++ {
		resp, err := fn()
		if err == nil {
			return resp, nil
		}

		lastErr = err

		// Check if error is retryable
		if !r.isRetryable(err) {
			return nil, err
		}

		// Check if we've exhausted retries
		if attempt == r.config.MaxRetries {
			break
		}

		// Calculate backoff
		backoff := r.calculateBackoff(attempt)

		// Wait with context
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
			// Continue to next attempt
		}
	}

	return result, lastErr
}

func (r *Retrier) isRetryable(err error) bool {
	// Check for provider errors
	var providerErr *providers.ProviderError
	if errors.As(err, &providerErr) {
		return providerErr.IsRetryable()
	}

	// Context errors are not retryable
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	// By default, consider other errors retryable
	return true
}

func (r *Retrier) calculateBackoff(attempt int) time.Duration {
	// Exponential backoff
	backoff := float64(r.config.InitialBackoff) * math.Pow(r.config.BackoffFactor, float64(attempt))

	// Apply max backoff
	if backoff > float64(r.config.MaxBackoff) {
		backoff = float64(r.config.MaxBackoff)
	}

	// Add jitter
	if r.config.Jitter > 0 {
		jitter := backoff * r.config.Jitter * (rand.Float64()*2 - 1)
		backoff += jitter
	}

	return time.Duration(backoff)
}
