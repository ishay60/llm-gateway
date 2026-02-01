package routing

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/ishaymac/llm-gateway/internal/config"
	"github.com/ishaymac/llm-gateway/internal/providers"
)

var (
	// ErrNoAvailableProvider indicates no provider is available
	ErrNoAvailableProvider = errors.New("no available provider")
	// ErrModelNotFound indicates the model was not found
	ErrModelNotFound = errors.New("model not found")
)

// Router handles routing requests to appropriate providers
type Router struct {
	mu              sync.RWMutex
	providers       map[string]providers.Provider
	modelConfigs    map[string]config.ModelConfig
	defaultProvider string
	circuitBreakers map[string]*CircuitBreaker
	fallbackConfig  config.FallbackTriggersConfig
}

// Config holds router configuration
type Config struct {
	DefaultProvider  string
	ModelConfigs     map[string]config.ModelConfig
	FallbackTriggers config.FallbackTriggersConfig
}

// NewRouter creates a new router
func NewRouter(cfg Config) *Router {
	if cfg.ModelConfigs == nil {
		cfg.ModelConfigs = config.DefaultModelConfigs()
	}

	return &Router{
		providers:       make(map[string]providers.Provider),
		modelConfigs:    cfg.ModelConfigs,
		defaultProvider: cfg.DefaultProvider,
		circuitBreakers: make(map[string]*CircuitBreaker),
		fallbackConfig:  cfg.FallbackTriggers,
	}
}

// RegisterProvider registers a provider with the router
func (r *Router) RegisterProvider(p providers.Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.providers[p.Name()] = p
	r.circuitBreakers[p.Name()] = NewCircuitBreaker(CircuitBreakerConfig{
		FailureThreshold: 5,
		SuccessThreshold: 2,
		Timeout:          30 * time.Second,
	})
}

// Route routes a request to the appropriate provider
func (r *Router) Route(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error) {
	providerName, model := r.resolveModel(req.Model)

	// Get fallback chain
	fallbacks := r.getFallbackChain(req.Model, req.GatewayOptions)

	// Try primary provider
	originalModel := req.Model
	req.Model = model

	resp, err := r.tryProvider(ctx, providerName, req)
	if err == nil {
		return resp, nil
	}

	// Try fallbacks
	for _, fb := range fallbacks {
		fbProvider, fbModel := r.resolveModel(fb)
		req.Model = fbModel

		resp, err = r.tryProvider(ctx, fbProvider, req)
		if err == nil {
			return resp, nil
		}
	}

	// Restore original model name for error reporting
	req.Model = originalModel
	return nil, err
}

// RouteStream routes a streaming request to the appropriate provider
func (r *Router) RouteStream(ctx context.Context, req *providers.ChatCompletionRequest) (providers.ChatCompletionStream, error) {
	providerName, model := r.resolveModel(req.Model)

	// Get fallback chain
	fallbacks := r.getFallbackChain(req.Model, req.GatewayOptions)

	// Try primary provider
	originalModel := req.Model
	req.Model = model

	stream, err := r.tryProviderStream(ctx, providerName, req)
	if err == nil {
		return stream, nil
	}

	// Try fallbacks
	for _, fb := range fallbacks {
		fbProvider, fbModel := r.resolveModel(fb)
		req.Model = fbModel

		stream, err = r.tryProviderStream(ctx, fbProvider, req)
		if err == nil {
			return stream, nil
		}
	}

	// Restore original model name for error reporting
	req.Model = originalModel
	return nil, err
}

func (r *Router) tryProvider(ctx context.Context, providerName string, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error) {
	r.mu.RLock()
	provider, ok := r.providers[providerName]
	cb := r.circuitBreakers[providerName]
	r.mu.RUnlock()

	if !ok {
		return nil, providers.ErrProviderNotFound
	}

	// Check circuit breaker
	if cb != nil && !cb.Allow() {
		return nil, providers.ErrProviderUnavailable
	}

	resp, err := provider.ChatCompletion(ctx, req)
	if err != nil {
		if cb != nil {
			cb.RecordFailure()
		}

		// Check if this is a retryable/fallback error
		if r.shouldFallback(err) {
			return nil, err
		}
		return nil, err
	}

	if cb != nil {
		cb.RecordSuccess()
	}

	return resp, nil
}

func (r *Router) tryProviderStream(ctx context.Context, providerName string, req *providers.ChatCompletionRequest) (providers.ChatCompletionStream, error) {
	r.mu.RLock()
	provider, ok := r.providers[providerName]
	cb := r.circuitBreakers[providerName]
	r.mu.RUnlock()

	if !ok {
		return nil, providers.ErrProviderNotFound
	}

	// Check circuit breaker
	if cb != nil && !cb.Allow() {
		return nil, providers.ErrProviderUnavailable
	}

	stream, err := provider.ChatCompletionStream(ctx, req)
	if err != nil {
		if cb != nil {
			cb.RecordFailure()
		}
		return nil, err
	}

	if cb != nil {
		cb.RecordSuccess()
	}

	return stream, nil
}

func (r *Router) resolveModel(model string) (providerName string, resolvedModel string) {
	// Check if model includes provider prefix (e.g., "anthropic/claude-3-opus")
	if parts := strings.SplitN(model, "/", 2); len(parts) == 2 {
		return parts[0], parts[1]
	}

	// Look up in model configs
	r.mu.RLock()
	defer r.mu.RUnlock()

	if cfg, ok := r.modelConfigs[model]; ok {
		return cfg.Provider, model
	}

	// Try to find provider that supports this model
	for _, p := range r.providers {
		if p.SupportsModel(model) {
			return p.Name(), model
		}
	}

	// Default provider
	return r.defaultProvider, model
}

func (r *Router) getFallbackChain(model string, opts *providers.GatewayOptions) []string {
	var fallbacks []string

	// Check request-level fallbacks first
	if opts != nil && len(opts.Fallback) > 0 {
		fallbacks = opts.Fallback
	} else {
		// Use model config fallbacks
		r.mu.RLock()
		if cfg, ok := r.modelConfigs[model]; ok {
			fallbacks = cfg.Fallback
		}
		r.mu.RUnlock()
	}

	return fallbacks
}

func (r *Router) shouldFallback(err error) bool {
	var providerErr *providers.ProviderError
	if !errors.As(err, &providerErr) {
		return false
	}

	// Check status codes
	for _, code := range r.fallbackConfig.StatusCodes {
		if providerErr.StatusCode == code {
			return true
		}
	}

	// Check error messages
	for _, contains := range r.fallbackConfig.ErrorContains {
		if strings.Contains(strings.ToLower(providerErr.Message), strings.ToLower(contains)) {
			return true
		}
	}

	return providerErr.IsRetryable()
}

// GetProvider returns a specific provider by name
func (r *Router) GetProvider(name string) (providers.Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.providers[name]
	return p, ok
}

// GetProviders returns all registered providers
func (r *Router) GetProviders() map[string]providers.Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make(map[string]providers.Provider)
	for k, v := range r.providers {
		result[k] = v
	}
	return result
}

// GetCircuitBreakerStates returns the state of all circuit breakers
func (r *Router) GetCircuitBreakerStates() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	states := make(map[string]string)
	for name, cb := range r.circuitBreakers {
		states[name] = cb.State().String()
	}
	return states
}

// GetModelConfig returns the configuration for a model
func (r *Router) GetModelConfig(model string) (config.ModelConfig, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cfg, ok := r.modelConfigs[model]
	return cfg, ok
}

// SetModelConfig sets the configuration for a model
func (r *Router) SetModelConfig(model string, cfg config.ModelConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.modelConfigs[model] = cfg
}
