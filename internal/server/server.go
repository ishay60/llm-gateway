package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"

	"github.com/ishaymac/llm-gateway/internal/analytics"
	"github.com/ishaymac/llm-gateway/internal/cache"
	"github.com/ishaymac/llm-gateway/internal/config"
	"github.com/ishaymac/llm-gateway/internal/metrics"
	"github.com/ishaymac/llm-gateway/internal/providers"
	"github.com/ishaymac/llm-gateway/internal/proxy"
	"github.com/ishaymac/llm-gateway/internal/ratelimit"
	"github.com/ishaymac/llm-gateway/internal/routing"
)

// Server represents the HTTP server
type Server struct {
	cfg         *config.Config
	router      *gin.Engine
	httpServer  *http.Server
	proxy       *proxy.Proxy
	metrics     *metrics.Metrics
	logger      *zap.Logger
	llmRouter   *routing.Router
	tracker     *analytics.Tracker
	cache       cache.Cache
	rateLimiter *ratelimit.Limiter
}

// New creates a new server
func New(cfg *config.Config, logger *zap.Logger) (*Server, error) {
	if logger == nil {
		var err error
		logger, err = zap.NewProduction()
		if err != nil {
			return nil, err
		}
	}

	// Create metrics
	m := metrics.NewMetrics("llm_gateway")

	// Create rate limiter
	var rateLimiter *ratelimit.Limiter
	if cfg.RateLimit.Enabled {
		rateLimiter = ratelimit.NewLimiter(ratelimit.Config{
			RequestsPerMinute: cfg.RateLimit.RequestsPerMinute,
			TokensPerMinute:   cfg.RateLimit.TokensPerMinute,
			BurstSize:         cfg.RateLimit.BurstSize,
			CleanupInterval:   cfg.RateLimit.CleanupInterval,
		})
	}

	// Create cache
	var c cache.Cache
	if cfg.Cache.Enabled {
		var err error
		c, err = cache.NewRedisCache(cache.Config{
			TTL:          cfg.Cache.TTL,
			RedisAddress: cfg.Cache.Redis.Address,
			RedisPassword: cfg.Cache.Redis.Password,
			RedisDB:      cfg.Cache.Redis.DB,
		})
		if err != nil {
			logger.Warn("failed to connect to Redis, using memory cache", zap.Error(err))
			c = cache.NewMemoryCache(cfg.Cache.TTL)
		}
	}

	// Create analytics tracker
	tracker := analytics.NewTracker(10000)

	// Set up budget tracking
	if cfg.Budget.Enabled {
		costTracker := tracker.GetCostTracker()
		costTracker.SetLimits(cfg.Budget.Limits, cfg.Budget.DefaultLimit, cfg.Budget.AlertAt)
	}

	// Create router with model configs
	modelConfigs := cfg.Routing.Models
	if modelConfigs == nil {
		modelConfigs = config.DefaultModelConfigs()
	}

	llmRouter := routing.NewRouter(routing.Config{
		DefaultProvider:  cfg.Routing.DefaultProvider,
		ModelConfigs:     modelConfigs,
		FallbackTriggers: cfg.Routing.FallbackTriggers,
	})

	// Register providers
	if cfg.Providers.OpenAI.Enabled && cfg.Providers.OpenAI.APIKey != "" {
		openai := providers.NewOpenAIProvider(providers.OpenAIConfig{
			APIKey:  cfg.Providers.OpenAI.APIKey,
			BaseURL: cfg.Providers.OpenAI.BaseURL,
			Timeout: cfg.Providers.OpenAI.Timeout,
		})
		llmRouter.RegisterProvider(openai)
		logger.Info("registered OpenAI provider")
	}

	if cfg.Providers.Anthropic.Enabled && cfg.Providers.Anthropic.APIKey != "" {
		anthropic := providers.NewAnthropicProvider(providers.AnthropicConfig{
			APIKey:  cfg.Providers.Anthropic.APIKey,
			BaseURL: cfg.Providers.Anthropic.BaseURL,
			Timeout: cfg.Providers.Anthropic.Timeout,
		})
		llmRouter.RegisterProvider(anthropic)
		logger.Info("registered Anthropic provider")
	}

	if cfg.Providers.Cohere.Enabled && cfg.Providers.Cohere.APIKey != "" {
		cohere := providers.NewCohereProvider(providers.CohereConfig{
			APIKey:  cfg.Providers.Cohere.APIKey,
			BaseURL: cfg.Providers.Cohere.BaseURL,
			Timeout: cfg.Providers.Cohere.Timeout,
		})
		llmRouter.RegisterProvider(cohere)
		logger.Info("registered Cohere provider")
	}

	// Create proxy
	p := proxy.NewProxy(
		llmRouter,
		c,
		rateLimiter,
		tracker,
		m,
		logger,
		proxy.Config{
			CacheEnabled:     cfg.Cache.Enabled,
			RateLimitEnabled: cfg.RateLimit.Enabled,
			BudgetEnabled:    cfg.Budget.Enabled,
			RetryConfig:      routing.DefaultRetryConfig(),
		},
	)

	// Set up Gin
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())

	s := &Server{
		cfg:         cfg,
		router:      r,
		proxy:       p,
		metrics:     m,
		logger:      logger,
		llmRouter:   llmRouter,
		tracker:     tracker,
		cache:       c,
		rateLimiter: rateLimiter,
	}

	s.setupRoutes()

	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	return s, nil
}

// Start starts the server
func (s *Server) Start() error {
	s.logger.Info("starting server", zap.Int("port", s.cfg.Server.Port))
	return s.httpServer.ListenAndServe()
}

// Stop gracefully stops the server
func (s *Server) Stop(ctx context.Context) error {
	s.logger.Info("stopping server")

	// Stop rate limiter cleanup
	if s.rateLimiter != nil {
		s.rateLimiter.Stop()
	}

	// Close cache connection
	if rc, ok := s.cache.(*cache.RedisCache); ok {
		rc.Close()
	}

	return s.httpServer.Shutdown(ctx)
}

func (s *Server) setupRoutes() {
	// Middleware
	s.router.Use(s.loggingMiddleware())
	s.router.Use(s.corsMiddleware())

	// Health endpoints
	s.router.GET("/health", s.handleHealth)
	s.router.GET("/health/providers", s.handleProvidersHealth)

	// Metrics endpoint
	if s.cfg.Metrics.Enabled {
		s.router.GET(s.cfg.Metrics.Path, gin.WrapH(promhttp.Handler()))
	}

	// OpenAI-compatible API
	v1 := s.router.Group("/v1")
	{
		v1.POST("/chat/completions", s.authMiddleware(), s.handleChatCompletions)
		v1.GET("/models", s.authMiddleware(), s.handleListModels)
	}

	// Gateway-specific API
	gateway := s.router.Group("/gateway/v1")
	gateway.Use(s.authMiddleware())
	{
		// Usage & Analytics
		gateway.GET("/usage", s.handleGetUsage)
		gateway.GET("/usage/costs", s.handleGetCosts)
		gateway.GET("/requests", s.handleGetRequests)

		// Providers
		gateway.GET("/providers", s.handleListProviders)
		gateway.GET("/providers/:name/health", s.handleProviderHealth)

		// Rate Limits
		gateway.GET("/limits", s.handleGetLimits)
		gateway.PUT("/limits", s.handleUpdateLimits)

		// Cache
		gateway.GET("/cache/stats", s.handleCacheStats)
		gateway.POST("/cache/clear", s.handleCacheClear)

		// Budget
		gateway.GET("/budget", s.handleGetBudget)
		gateway.PUT("/budget", s.handleUpdateBudget)
	}
}

func (s *Server) loggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		s.logger.Info("request completed",
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		)
	}
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Gateway-User-ID")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract API key from Authorization header
		auth := c.GetHeader("Authorization")
		if auth == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": map[string]interface{}{
					"message": "missing authorization header",
					"type":    "invalid_request_error",
				},
			})
			c.Abort()
			return
		}

		// For now, accept any Bearer token as the user ID
		// In production, you would validate against a database
		if len(auth) > 7 && auth[:7] == "Bearer " {
			userID := auth[7:]
			c.Set("user_id", userID)
		} else {
			c.Set("user_id", auth)
		}

		c.Next()
	}
}

// GetProxy returns the proxy for testing
func (s *Server) GetProxy() *proxy.Proxy {
	return s.proxy
}

// GetRouter returns the Gin router for testing
func (s *Server) GetRouter() *gin.Engine {
	return s.router
}
