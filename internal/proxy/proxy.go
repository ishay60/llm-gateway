package proxy

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/ishaymac/llm-gateway/internal/analytics"
	"github.com/ishaymac/llm-gateway/internal/cache"
	"github.com/ishaymac/llm-gateway/internal/metrics"
	"github.com/ishaymac/llm-gateway/internal/providers"
	"github.com/ishaymac/llm-gateway/internal/ratelimit"
	"github.com/ishaymac/llm-gateway/internal/routing"
)

// Proxy handles proxying requests to LLM providers
type Proxy struct {
	router      *routing.Router
	retrier     *routing.Retrier
	cache       cache.Cache
	rateLimiter *ratelimit.Limiter
	tracker     *analytics.Tracker
	metrics     *metrics.Metrics
	logger      *zap.Logger

	cacheEnabled     bool
	rateLimitEnabled bool
	budgetEnabled    bool
}

// Config holds proxy configuration
type Config struct {
	CacheEnabled     bool
	RateLimitEnabled bool
	BudgetEnabled    bool
	RetryConfig      routing.RetryConfig
}

// NewProxy creates a new proxy
func NewProxy(
	router *routing.Router,
	cache cache.Cache,
	rateLimiter *ratelimit.Limiter,
	tracker *analytics.Tracker,
	m *metrics.Metrics,
	logger *zap.Logger,
	cfg Config,
) *Proxy {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Proxy{
		router:           router,
		retrier:          routing.NewRetrier(cfg.RetryConfig),
		cache:            cache,
		rateLimiter:      rateLimiter,
		tracker:          tracker,
		metrics:          m,
		logger:           logger,
		cacheEnabled:     cfg.CacheEnabled,
		rateLimitEnabled: cfg.RateLimitEnabled,
		budgetEnabled:    cfg.BudgetEnabled,
	}
}

// ChatCompletion handles a chat completion request
func (p *Proxy) ChatCompletion(ctx context.Context, req *providers.ChatCompletionRequest, userID string) (*providers.ChatCompletionResponse, error) {
	requestID := uuid.New().String()
	start := time.Now()

	p.logger.Info("processing chat completion request",
		zap.String("request_id", requestID),
		zap.String("user_id", userID),
		zap.String("model", req.Model),
	)

	// Check rate limit
	if p.rateLimitEnabled && p.rateLimiter != nil {
		if !p.rateLimiter.Allow(userID) {
			p.logger.Warn("rate limit exceeded",
				zap.String("request_id", requestID),
				zap.String("user_id", userID),
			)
			if p.metrics != nil {
				p.metrics.RecordRateLimitHit(userID, "request")
			}
			return nil, errors.New("rate limit exceeded")
		}
	}

	// Check budget
	if p.budgetEnabled && p.tracker != nil {
		costTracker := p.tracker.GetCostTracker()
		estimatedCost := costTracker.EstimateCost(req)

		if err := costTracker.CheckBudget(userID, estimatedCost); err != nil {
			if errors.Is(err, analytics.ErrBudgetExceeded) {
				p.logger.Warn("budget exceeded",
					zap.String("request_id", requestID),
					zap.String("user_id", userID),
				)
				return nil, err
			}
			// Budget warning - log but continue
			p.logger.Warn("approaching budget limit",
				zap.String("request_id", requestID),
				zap.String("user_id", userID),
			)
		}
	}

	// Check cache (only for non-streaming requests)
	shouldCache := p.cacheEnabled && p.cache != nil && !req.Stream
	if req.GatewayOptions != nil {
		shouldCache = shouldCache && req.GatewayOptions.Cache
	}

	if shouldCache {
		cacheStart := time.Now()
		if cached, err := p.cache.Get(ctx, req); err == nil {
			p.logger.Info("cache hit",
				zap.String("request_id", requestID),
			)
			if p.metrics != nil {
				p.metrics.RecordCacheHit("exact")
				p.metrics.CacheLatency.Observe(time.Since(cacheStart).Seconds())
			}

			// Log the cached response
			if p.tracker != nil {
				cost := p.tracker.GetCostTracker().CalculateCost(
					cached.Model,
					cached.Usage.PromptTokens,
					cached.Usage.CompletionTokens,
				)
				log := analytics.CreateLog(requestID, userID, req, cached, time.Since(start).Seconds()*1000, cost, nil)
				p.tracker.Log(log)
			}

			return cached, nil
		}
		if p.metrics != nil {
			p.metrics.RecordCacheMiss()
		}
	}

	// Route request with retry
	var resp *providers.ChatCompletionResponse
	var err error

	resp, err = p.retrier.DoWithResult(ctx, func() (*providers.ChatCompletionResponse, error) {
		return p.router.Route(ctx, req)
	})

	latencyMS := time.Since(start).Seconds() * 1000

	if err != nil {
		p.logger.Error("request failed",
			zap.String("request_id", requestID),
			zap.Error(err),
		)

		if p.metrics != nil {
			p.metrics.RecordRequest("unknown", req.Model, "error", time.Since(start).Seconds())
		}

		if p.tracker != nil {
			log := analytics.CreateLog(requestID, userID, req, nil, latencyMS, 0, err)
			p.tracker.Log(log)
		}

		return nil, err
	}

	// Calculate cost
	var cost float64
	if p.tracker != nil {
		cost = p.tracker.GetCostTracker().CalculateCost(
			resp.Model,
			resp.Usage.PromptTokens,
			resp.Usage.CompletionTokens,
		)
		p.tracker.GetCostTracker().AddCost(userID, cost)
	}

	// Record metrics
	if p.metrics != nil {
		p.metrics.RecordRequest(resp.Provider, resp.Model, "success", time.Since(start).Seconds())
		p.metrics.RecordTokens(resp.Provider, resp.Model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
		p.metrics.RecordCost(resp.Provider, resp.Model, userID, cost)
		p.metrics.RecordProviderLatency(resp.Provider, time.Since(start).Seconds())
	}

	// Log request
	if p.tracker != nil {
		log := analytics.CreateLog(requestID, userID, req, resp, latencyMS, cost, nil)
		p.tracker.Log(log)
	}

	// Cache response
	if shouldCache {
		if err := p.cache.Set(ctx, req, resp); err != nil {
			p.logger.Warn("failed to cache response",
				zap.String("request_id", requestID),
				zap.Error(err),
			)
		}
	}

	// Add gateway metadata to response
	resp.LatencyMS = latencyMS
	resp.Cost = cost

	p.logger.Info("request completed",
		zap.String("request_id", requestID),
		zap.String("provider", resp.Provider),
		zap.String("model", resp.Model),
		zap.Float64("latency_ms", latencyMS),
		zap.Float64("cost", cost),
	)

	return resp, nil
}

// ChatCompletionStream handles a streaming chat completion request
func (p *Proxy) ChatCompletionStream(ctx context.Context, req *providers.ChatCompletionRequest, userID string) (providers.ChatCompletionStream, error) {
	requestID := uuid.New().String()
	start := time.Now()

	p.logger.Info("processing streaming chat completion request",
		zap.String("request_id", requestID),
		zap.String("user_id", userID),
		zap.String("model", req.Model),
	)

	// Check rate limit
	if p.rateLimitEnabled && p.rateLimiter != nil {
		if !p.rateLimiter.Allow(userID) {
			p.logger.Warn("rate limit exceeded",
				zap.String("request_id", requestID),
				zap.String("user_id", userID),
			)
			if p.metrics != nil {
				p.metrics.RecordRateLimitHit(userID, "request")
			}
			return nil, errors.New("rate limit exceeded")
		}
	}

	// Check budget
	if p.budgetEnabled && p.tracker != nil {
		costTracker := p.tracker.GetCostTracker()
		estimatedCost := costTracker.EstimateCost(req)

		if err := costTracker.CheckBudget(userID, estimatedCost); err != nil {
			if errors.Is(err, analytics.ErrBudgetExceeded) {
				p.logger.Warn("budget exceeded",
					zap.String("request_id", requestID),
					zap.String("user_id", userID),
				)
				return nil, err
			}
		}
	}

	// Route streaming request
	stream, err := p.router.RouteStream(ctx, req)
	if err != nil {
		p.logger.Error("streaming request failed",
			zap.String("request_id", requestID),
			zap.Error(err),
		)

		if p.metrics != nil {
			p.metrics.RecordRequest("unknown", req.Model, "error", time.Since(start).Seconds())
		}

		return nil, err
	}

	// Wrap stream to track metrics
	return &trackedStream{
		stream:    stream,
		proxy:     p,
		userID:    userID,
		requestID: requestID,
		model:     req.Model,
		start:     start,
	}, nil
}

// trackedStream wraps a stream to track metrics
type trackedStream struct {
	stream    providers.ChatCompletionStream
	proxy     *Proxy
	userID    string
	requestID string
	model     string
	start     time.Time
	provider  string
	tokens    int
}

func (s *trackedStream) Recv() (*providers.ChatCompletionChunk, error) {
	chunk, err := s.stream.Recv()
	if err != nil {
		return nil, err
	}

	if s.provider == "" && chunk.Model != "" {
		s.provider = "unknown" // Would need to track this properly
	}

	// Count content tokens (rough estimate)
	for _, choice := range chunk.Choices {
		s.tokens += len(choice.Delta.Content) / 4 // Rough token estimate
	}

	return chunk, nil
}

func (s *trackedStream) Close() error {
	err := s.stream.Close()

	// Record final metrics
	if s.proxy.metrics != nil {
		s.proxy.metrics.RecordRequest(s.provider, s.model, "success", time.Since(s.start).Seconds())
	}

	s.proxy.logger.Info("streaming request completed",
		zap.String("request_id", s.requestID),
		zap.Float64("duration_ms", time.Since(s.start).Seconds()*1000),
	)

	return err
}

// GetRouter returns the router
func (p *Proxy) GetRouter() *routing.Router {
	return p.router
}

// GetTracker returns the analytics tracker
func (p *Proxy) GetTracker() *analytics.Tracker {
	return p.tracker
}

// GetCache returns the cache
func (p *Proxy) GetCache() cache.Cache {
	return p.cache
}

// GetRateLimiter returns the rate limiter
func (p *Proxy) GetRateLimiter() *ratelimit.Limiter {
	return p.rateLimiter
}
