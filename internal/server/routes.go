package server

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/ishay60/llm-gateway/internal/analytics"
	"github.com/ishay60/llm-gateway/internal/providers"
	"github.com/ishay60/llm-gateway/internal/proxy"
)

// ChatCompletionRequest extends the provider request with gateway options
type ChatCompletionRequest struct {
	Model       string              `json:"model" binding:"required"`
	Messages    []providers.Message `json:"messages" binding:"required"`
	Temperature *float64            `json:"temperature,omitempty"`
	MaxTokens   *int                `json:"max_tokens,omitempty"`
	TopP        *float64            `json:"top_p,omitempty"`
	Stream      bool                `json:"stream,omitempty"`
	Stop        []string            `json:"stop,omitempty"`
	User        string              `json:"user,omitempty"`

	// Gateway-specific options
	XGateway *providers.GatewayOptions `json:"x-gateway,omitempty"`
}

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "healthy",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleProvidersHealth(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	providerStatus := make(map[string]interface{})
	allProviders := s.llmRouter.GetProviders()

	for name, p := range allProviders {
		err := p.Health(ctx)
		status := "healthy"
		if err != nil {
			status = "unhealthy"
		}
		providerStatus[name] = map[string]interface{}{
			"status": status,
		}
		s.metrics.SetProviderHealth(name, err == nil)
	}

	// Add circuit breaker states
	cbStates := s.llmRouter.GetCircuitBreakerStates()

	c.JSON(http.StatusOK, gin.H{
		"providers":        providerStatus,
		"circuit_breakers": cbStates,
	})
}

func (s *Server) handleChatCompletions(c *gin.Context) {
	var req ChatCompletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "invalid_request_error",
			},
		})
		return
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	// Convert to provider request
	providerReq := &providers.ChatCompletionRequest{
		Model:          req.Model,
		Messages:       req.Messages,
		Temperature:    req.Temperature,
		MaxTokens:      req.MaxTokens,
		TopP:           req.TopP,
		Stream:         req.Stream,
		Stop:           req.Stop,
		User:           req.User,
		GatewayOptions: req.XGateway,
	}

	// Check for gateway options in headers
	if providerReq.GatewayOptions == nil {
		providerReq.GatewayOptions = &providers.GatewayOptions{}
	}
	if c.GetHeader("X-Gateway-Cache") == "true" {
		providerReq.GatewayOptions.Cache = true
	}
	if budgetID := c.GetHeader("X-Gateway-Budget-ID"); budgetID != "" {
		providerReq.GatewayOptions.BudgetID = budgetID
	}

	if req.Stream {
		s.handleStreamingChatCompletion(c, providerReq, userIDStr)
		return
	}

	resp, err := s.proxy.ChatCompletion(c.Request.Context(), providerReq, userIDStr)
	if err != nil {
		statusCode := http.StatusInternalServerError

		// Check for specific error types
		switch err.Error() {
		case "rate limit exceeded":
			statusCode = http.StatusTooManyRequests
		case "budget limit exceeded":
			statusCode = http.StatusPaymentRequired
		}

		c.JSON(statusCode, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "gateway_error",
			},
		})
		return
	}

	// Return OpenAI-compatible response
	c.JSON(http.StatusOK, resp)
}

func (s *Server) handleStreamingChatCompletion(c *gin.Context, req *providers.ChatCompletionRequest, userID string) {
	sw, err := proxy.NewStreamWriter(c.Writer)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": map[string]interface{}{
				"message": "streaming not supported",
				"type":    "gateway_error",
			},
		})
		return
	}

	stream, err := s.proxy.ChatCompletionStream(c.Request.Context(), req, userID)
	if err != nil {
		_ = sw.WriteError(err)
		return
	}

	if err := proxy.StreamFromProvider(stream, sw); err != nil && err != io.EOF {
		s.logger.Error("streaming error", zap.Error(err))
	}
}

func (s *Server) handleListModels(c *gin.Context) {
	// Return available models based on registered providers
	models := []map[string]interface{}{}

	providers := s.llmRouter.GetProviders()
	for providerName := range providers {
		switch providerName {
		case "openai":
			models = append(models,
				map[string]interface{}{"id": "gpt-4", "object": "model", "owned_by": "openai"},
				map[string]interface{}{"id": "gpt-4-turbo", "object": "model", "owned_by": "openai"},
				map[string]interface{}{"id": "gpt-3.5-turbo", "object": "model", "owned_by": "openai"},
			)
		case "anthropic":
			models = append(models,
				map[string]interface{}{"id": "claude-3-opus", "object": "model", "owned_by": "anthropic"},
				map[string]interface{}{"id": "claude-3-sonnet", "object": "model", "owned_by": "anthropic"},
				map[string]interface{}{"id": "claude-3-haiku", "object": "model", "owned_by": "anthropic"},
			)
		case "cohere":
			models = append(models,
				map[string]interface{}{"id": "command", "object": "model", "owned_by": "cohere"},
				map[string]interface{}{"id": "command-r", "object": "model", "owned_by": "cohere"},
			)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"object": "list",
		"data":   models,
	})
}

func (s *Server) handleGetUsage(c *gin.Context) {
	since := time.Now().Add(-24 * time.Hour) // Default: last 24 hours

	if sinceStr := c.Query("since"); sinceStr != "" {
		if parsed, err := time.Parse(time.RFC3339, sinceStr); err == nil {
			since = parsed
		}
	}

	stats := s.tracker.GetUsageStats(since)
	c.JSON(http.StatusOK, stats)
}

func (s *Server) handleGetCosts(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	costTracker := s.tracker.GetCostTracker()
	breakdown := costTracker.GetCostBreakdown(userIDStr)

	c.JSON(http.StatusOK, breakdown)
}

func (s *Server) handleGetRequests(c *gin.Context) {
	limit := 100
	if limitStr := c.Query("limit"); limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil {
			limit = parsed
		}
	}

	offset := 0
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if parsed, err := strconv.Atoi(offsetStr); err == nil {
			offset = parsed
		}
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	opts := analytics.QueryOptions{
		UserID: userIDStr,
		Limit:  limit,
		Offset: offset,
	}

	if provider := c.Query("provider"); provider != "" {
		opts.Provider = provider
	}
	if model := c.Query("model"); model != "" {
		opts.Model = model
	}
	if status := c.Query("status"); status != "" {
		opts.Status = status
	}

	logs := s.tracker.Query(c.Request.Context(), opts)

	c.JSON(http.StatusOK, gin.H{
		"data":   logs,
		"limit":  limit,
		"offset": offset,
		"count":  len(logs),
	})
}

func (s *Server) handleListProviders(c *gin.Context) {
	providers := s.llmRouter.GetProviders()
	cbStates := s.llmRouter.GetCircuitBreakerStates()

	result := make([]map[string]interface{}, 0)
	for name := range providers {
		result = append(result, map[string]interface{}{
			"name":            name,
			"enabled":         true,
			"circuit_breaker": cbStates[name],
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"providers": result,
	})
}

func (s *Server) handleProviderHealth(c *gin.Context) {
	name := c.Param("name")

	provider, ok := s.llmRouter.GetProvider(name)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"error": map[string]interface{}{
				"message": "provider not found",
				"type":    "invalid_request_error",
			},
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	err := provider.Health(ctx)
	status := "healthy"
	if err != nil {
		status = "unhealthy"
	}

	c.JSON(http.StatusOK, gin.H{
		"provider": name,
		"status":   status,
	})
}

func (s *Server) handleGetLimits(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	stats := s.rateLimiter.GetStats(userIDStr)

	c.JSON(http.StatusOK, gin.H{
		"user_id":             userIDStr,
		"requests_remaining":  stats.RequestsRemaining,
		"tokens_remaining":    stats.TokensRemaining,
		"requests_per_minute": s.cfg.RateLimit.RequestsPerMinute,
		"tokens_per_minute":   s.cfg.RateLimit.TokensPerMinute,
	})
}

func (s *Server) handleUpdateLimits(c *gin.Context) {
	var req struct {
		RequestsPerMinute int `json:"requests_per_minute"`
		TokensPerMinute   int `json:"tokens_per_minute"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "invalid_request_error",
			},
		})
		return
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	s.rateLimiter.SetLimit(userIDStr, req.RequestsPerMinute, req.TokensPerMinute)

	c.JSON(http.StatusOK, gin.H{
		"status":  "updated",
		"user_id": userIDStr,
	})
}

func (s *Server) handleCacheStats(c *gin.Context) {
	if s.cache == nil {
		c.JSON(http.StatusOK, gin.H{
			"enabled": false,
		})
		return
	}

	stats, err := s.cache.Stats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "gateway_error",
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"enabled": true,
		"stats":   stats,
	})
}

func (s *Server) handleCacheClear(c *gin.Context) {
	if s.cache == nil {
		c.JSON(http.StatusOK, gin.H{
			"status": "cache not enabled",
		})
		return
	}

	if err := s.cache.Clear(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "gateway_error",
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "cleared",
	})
}

func (s *Server) handleGetBudget(c *gin.Context) {
	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	costTracker := s.tracker.GetCostTracker()
	breakdown := costTracker.GetCostBreakdown(userIDStr)

	c.JSON(http.StatusOK, breakdown)
}

func (s *Server) handleUpdateBudget(c *gin.Context) {
	var req struct {
		Limit float64 `json:"limit" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": err.Error(),
				"type":    "invalid_request_error",
			},
		})
		return
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	costTracker := s.tracker.GetCostTracker()
	costTracker.SetLimit(userIDStr, req.Limit)

	c.JSON(http.StatusOK, gin.H{
		"status":  "updated",
		"user_id": userIDStr,
		"limit":   req.Limit,
	})
}
