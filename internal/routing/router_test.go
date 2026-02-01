package routing

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ishaymac/llm-gateway/internal/config"
	"github.com/ishaymac/llm-gateway/internal/providers"
)

// mockProvider is a mock implementation of the Provider interface
type mockProvider struct {
	name           string
	supportedModel string
	response       *providers.ChatCompletionResponse
	err            error
}

func (m *mockProvider) Name() string {
	return m.name
}

func (m *mockProvider) ChatCompletion(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.response, nil
}

func (m *mockProvider) ChatCompletionStream(ctx context.Context, req *providers.ChatCompletionRequest) (providers.ChatCompletionStream, error) {
	return nil, nil
}

func (m *mockProvider) SupportsModel(model string) bool {
	return model == m.supportedModel
}

func (m *mockProvider) Health(ctx context.Context) error {
	return nil
}

func TestRouterRegisterProvider(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
	})

	provider := &mockProvider{name: "openai"}
	router.RegisterProvider(provider)

	p, ok := router.GetProvider("openai")
	assert.True(t, ok)
	assert.Equal(t, "openai", p.Name())
}

func TestRouterRoute(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
		ModelConfigs: map[string]config.ModelConfig{
			"gpt-4": {
				Provider: "openai",
				Fallback: []string{"anthropic/claude-3-opus"},
			},
		},
	})

	expectedResp := &providers.ChatCompletionResponse{
		ID:       "test-123",
		Provider: "openai",
	}

	router.RegisterProvider(&mockProvider{
		name:           "openai",
		supportedModel: "gpt-4",
		response:       expectedResp,
	})

	req := &providers.ChatCompletionRequest{
		Model: "gpt-4",
		Messages: []providers.Message{
			{Role: "user", Content: "Hello"},
		},
	}

	resp, err := router.Route(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "test-123", resp.ID)
	assert.Equal(t, "openai", resp.Provider)
}

func TestRouterFallback(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
		ModelConfigs: map[string]config.ModelConfig{
			"gpt-4": {
				Provider: "openai",
				Fallback: []string{"anthropic/claude-3-opus"},
			},
		},
		FallbackTriggers: config.FallbackTriggersConfig{
			StatusCodes: []int{500},
		},
	})

	// Primary provider fails
	router.RegisterProvider(&mockProvider{
		name:           "openai",
		supportedModel: "gpt-4",
		err: &providers.ProviderError{
			Provider:   "openai",
			StatusCode: 500,
			Message:    "Internal server error",
			Retryable:  true,
		},
	})

	// Fallback succeeds
	fallbackResp := &providers.ChatCompletionResponse{
		ID:       "fallback-123",
		Provider: "anthropic",
	}
	router.RegisterProvider(&mockProvider{
		name:           "anthropic",
		supportedModel: "claude-3-opus",
		response:       fallbackResp,
	})

	req := &providers.ChatCompletionRequest{
		Model: "gpt-4",
		Messages: []providers.Message{
			{Role: "user", Content: "Hello"},
		},
	}

	resp, err := router.Route(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "fallback-123", resp.ID)
	assert.Equal(t, "anthropic", resp.Provider)
}

func TestRouterResolveModelWithPrefix(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
	})

	provider, model := router.resolveModel("anthropic/claude-3-opus")
	assert.Equal(t, "anthropic", provider)
	assert.Equal(t, "claude-3-opus", model)
}

func TestRouterResolveModelFromConfig(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
		ModelConfigs: map[string]config.ModelConfig{
			"gpt-4": {
				Provider: "openai",
			},
		},
	})

	provider, model := router.resolveModel("gpt-4")
	assert.Equal(t, "openai", provider)
	assert.Equal(t, "gpt-4", model)
}

func TestRouterGetCircuitBreakerStates(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
	})

	router.RegisterProvider(&mockProvider{name: "openai"})
	router.RegisterProvider(&mockProvider{name: "anthropic"})

	states := router.GetCircuitBreakerStates()

	assert.Contains(t, states, "openai")
	assert.Contains(t, states, "anthropic")
	assert.Equal(t, "closed", states["openai"])
	assert.Equal(t, "closed", states["anthropic"])
}

func TestRouterSetModelConfig(t *testing.T) {
	router := NewRouter(Config{
		DefaultProvider: "openai",
	})

	cfg := config.ModelConfig{
		Provider:        "anthropic",
		Fallback:        []string{"openai/gpt-4"},
		MaxTokens:       100000,
		CostPer1kInput:  0.01,
		CostPer1kOutput: 0.02,
	}

	router.SetModelConfig("claude-3-opus", cfg)

	retrieved, ok := router.GetModelConfig("claude-3-opus")
	assert.True(t, ok)
	assert.Equal(t, "anthropic", retrieved.Provider)
	assert.Equal(t, 100000, retrieved.MaxTokens)
}

func TestRetrier(t *testing.T) {
	retrier := NewRetrier(RetryConfig{
		MaxRetries:     3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		BackoffFactor:  2.0,
		Jitter:         0,
	})

	attempts := 0
	err := retrier.Do(context.Background(), func() error {
		attempts++
		if attempts < 3 {
			return &providers.ProviderError{
				Provider:  "test",
				Message:   "retry error",
				Retryable: true,
			}
		}
		return nil
	})

	assert.NoError(t, err)
	assert.Equal(t, 3, attempts)
}

func TestRetrierMaxRetries(t *testing.T) {
	retrier := NewRetrier(RetryConfig{
		MaxRetries:     2,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		BackoffFactor:  2.0,
	})

	attempts := 0
	err := retrier.Do(context.Background(), func() error {
		attempts++
		return &providers.ProviderError{
			Provider:  "test",
			Message:   "always fails",
			Retryable: true,
		}
	})

	assert.Error(t, err)
	assert.Equal(t, 3, attempts) // Initial + 2 retries
}

func TestRetrierNonRetryable(t *testing.T) {
	retrier := NewRetrier(RetryConfig{
		MaxRetries:     3,
		InitialBackoff: 10 * time.Millisecond,
	})

	attempts := 0
	err := retrier.Do(context.Background(), func() error {
		attempts++
		return &providers.ProviderError{
			Provider:  "test",
			Message:   "non-retryable",
			Retryable: false,
		}
	})

	assert.Error(t, err)
	assert.Equal(t, 1, attempts) // No retries for non-retryable errors
}
