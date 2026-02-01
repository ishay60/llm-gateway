//go:build integration
// +build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ishaymac/llm-gateway/internal/cache"
	"github.com/ishaymac/llm-gateway/internal/providers"
)

func TestMemoryCache(t *testing.T) {
	c := cache.NewMemoryCache(1 * time.Hour)
	ctx := context.Background()

	req := &providers.ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []providers.Message{
			{Role: "user", Content: "Hello, world!"},
		},
	}

	resp := &providers.ChatCompletionResponse{
		ID:      "chatcmpl-123",
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   "gpt-3.5-turbo",
		Choices: []providers.Choice{
			{
				Index: 0,
				Message: providers.Message{
					Role:    "assistant",
					Content: "Hello! How can I help you today?",
				},
				FinishReason: "stop",
			},
		},
		Usage: providers.Usage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
	}

	// Cache miss
	_, err := c.Get(ctx, req)
	assert.ErrorIs(t, err, cache.ErrCacheMiss)

	// Set cache
	err = c.Set(ctx, req, resp)
	require.NoError(t, err)

	// Cache hit
	cached, err := c.Get(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, resp.ID, cached.ID)
	assert.True(t, cached.CachedResult)
}

func TestMemoryCacheExpiration(t *testing.T) {
	c := cache.NewMemoryCache(100 * time.Millisecond)
	ctx := context.Background()

	req := &providers.ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []providers.Message{
			{Role: "user", Content: "Test expiration"},
		},
	}

	resp := &providers.ChatCompletionResponse{
		ID: "chatcmpl-456",
	}

	// Set cache
	err := c.Set(ctx, req, resp)
	require.NoError(t, err)

	// Immediately retrieve
	_, err = c.Get(ctx, req)
	require.NoError(t, err)

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Should be expired
	_, err = c.Get(ctx, req)
	assert.ErrorIs(t, err, cache.ErrCacheMiss)
}

func TestMemoryCacheDelete(t *testing.T) {
	c := cache.NewMemoryCache(1 * time.Hour)
	ctx := context.Background()

	req := &providers.ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []providers.Message{
			{Role: "user", Content: "Delete test"},
		},
	}

	resp := &providers.ChatCompletionResponse{
		ID: "chatcmpl-789",
	}

	// Set cache
	err := c.Set(ctx, req, resp)
	require.NoError(t, err)

	// Delete
	err = c.Delete(ctx, req)
	require.NoError(t, err)

	// Should be gone
	_, err = c.Get(ctx, req)
	assert.ErrorIs(t, err, cache.ErrCacheMiss)
}

func TestMemoryCacheClear(t *testing.T) {
	c := cache.NewMemoryCache(1 * time.Hour)
	ctx := context.Background()

	// Add multiple entries
	for i := 0; i < 5; i++ {
		req := &providers.ChatCompletionRequest{
			Model: "gpt-3.5-turbo",
			Messages: []providers.Message{
				{Role: "user", Content: "Test " + string(rune('0'+i))},
			},
		}
		resp := &providers.ChatCompletionResponse{ID: "test-" + string(rune('0'+i))}
		err := c.Set(ctx, req, resp)
		require.NoError(t, err)
	}

	// Clear
	err := c.Clear(ctx)
	require.NoError(t, err)

	// Check stats
	stats, err := c.Stats(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(0), stats.TotalKeys)
}

func TestMemoryCacheStats(t *testing.T) {
	c := cache.NewMemoryCache(1 * time.Hour)
	ctx := context.Background()

	req := &providers.ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []providers.Message{
			{Role: "user", Content: "Stats test"},
		},
	}

	resp := &providers.ChatCompletionResponse{ID: "stats-test"}

	// Generate some hits and misses
	c.Get(ctx, req) // Miss
	c.Get(ctx, req) // Miss

	c.Set(ctx, req, resp)

	c.Get(ctx, req) // Hit
	c.Get(ctx, req) // Hit
	c.Get(ctx, req) // Hit

	stats, err := c.Stats(ctx)
	require.NoError(t, err)

	assert.Equal(t, int64(3), stats.Hits)
	assert.Equal(t, int64(2), stats.Misses)
	assert.InDelta(t, 0.6, stats.HitRate, 0.01)
}
