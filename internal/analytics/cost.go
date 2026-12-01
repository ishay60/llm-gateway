package analytics

import (
	"errors"
	"sync"

	"github.com/ishay60/llm-gateway/internal/config"
	"github.com/ishay60/llm-gateway/internal/providers"
)

var (
	// ErrBudgetExceeded indicates the budget limit has been exceeded
	ErrBudgetExceeded = errors.New("budget limit exceeded")
	// ErrBudgetWarning indicates approaching budget limit
	ErrBudgetWarning = errors.New("approaching budget limit")
)

// CostTracker tracks costs per user/org
type CostTracker struct {
	mu           sync.RWMutex
	costs        map[string]float64
	limits       map[string]float64
	defaultLimit float64
	alertAt      float64 // Percentage (0-1)
	modelCosts   map[string]config.ModelConfig
}

// NewCostTracker creates a new cost tracker
func NewCostTracker() *CostTracker {
	return &CostTracker{
		costs:        make(map[string]float64),
		limits:       make(map[string]float64),
		defaultLimit: 100.0, // $100 default
		alertAt:      0.8,   // Alert at 80%
		modelCosts:   config.DefaultModelConfigs(),
	}
}

// SetLimits sets budget limits
func (c *CostTracker) SetLimits(limits map[string]float64, defaultLimit, alertAt float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.limits = limits
	c.defaultLimit = defaultLimit
	c.alertAt = alertAt
}

// SetModelCosts sets model cost configurations
func (c *CostTracker) SetModelCosts(costs map[string]config.ModelConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.modelCosts = costs
}

// CalculateCost calculates the cost for a response
func (c *CostTracker) CalculateCost(model string, inputTokens, outputTokens int) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cfg, ok := c.modelCosts[model]
	if !ok {
		// Default cost if model not found
		return (float64(inputTokens) * 0.001 / 1000) + (float64(outputTokens) * 0.002 / 1000)
	}

	inputCost := float64(inputTokens) * cfg.CostPer1kInput / 1000
	outputCost := float64(outputTokens) * cfg.CostPer1kOutput / 1000

	return inputCost + outputCost
}

// AddCost adds cost for a user
func (c *CostTracker) AddCost(userID string, cost float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.costs[userID] += cost
}

// GetCost returns the total cost for a user
func (c *CostTracker) GetCost(userID string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.costs[userID]
}

// GetLimit returns the budget limit for a user
func (c *CostTracker) GetLimit(userID string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if limit, ok := c.limits[userID]; ok {
		return limit
	}
	return c.defaultLimit
}

// SetLimit sets the budget limit for a user
func (c *CostTracker) SetLimit(userID string, limit float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.limits[userID] = limit
}

// GetRemaining returns the remaining budget for a user
func (c *CostTracker) GetRemaining(userID string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	limit := c.defaultLimit
	if l, ok := c.limits[userID]; ok {
		limit = l
	}

	return limit - c.costs[userID]
}

// CheckBudget checks if a user has budget remaining
func (c *CostTracker) CheckBudget(userID string, estimatedCost float64) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	limit := c.defaultLimit
	if l, ok := c.limits[userID]; ok {
		limit = l
	}

	currentCost := c.costs[userID]
	projectedCost := currentCost + estimatedCost

	if projectedCost > limit {
		return ErrBudgetExceeded
	}

	if projectedCost > limit*c.alertAt {
		return ErrBudgetWarning
	}

	return nil
}

// GetAllCosts returns all user costs
func (c *CostTracker) GetAllCosts() map[string]float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string]float64)
	for k, v := range c.costs {
		result[k] = v
	}
	return result
}

// ResetCost resets cost for a user
func (c *CostTracker) ResetCost(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.costs, userID)
}

// ResetAllCosts resets all costs
func (c *CostTracker) ResetAllCosts() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.costs = make(map[string]float64)
}

// GetCostBreakdown returns a cost breakdown for a user
func (c *CostTracker) GetCostBreakdown(userID string) CostBreakdown {
	cost := c.GetCost(userID)
	limit := c.GetLimit(userID)
	remaining := limit - cost

	percentage := 0.0
	if limit > 0 {
		percentage = cost / limit * 100
	}

	return CostBreakdown{
		UserID:          userID,
		TotalCost:       cost,
		BudgetLimit:     limit,
		BudgetRemaining: remaining,
		UsagePercent:    percentage,
		AtRisk:          percentage >= c.alertAt*100,
		Exceeded:        cost >= limit,
	}
}

// CostBreakdown represents a cost breakdown for a user
type CostBreakdown struct {
	UserID          string  `json:"user_id"`
	TotalCost       float64 `json:"total_cost"`
	BudgetLimit     float64 `json:"budget_limit"`
	BudgetRemaining float64 `json:"budget_remaining"`
	UsagePercent    float64 `json:"usage_percent"`
	AtRisk          bool    `json:"at_risk"`
	Exceeded        bool    `json:"exceeded"`
}

// EstimateCost estimates the cost for a request
func (c *CostTracker) EstimateCost(req *providers.ChatCompletionRequest) float64 {
	// Estimate input tokens from messages
	inputTokens := 0
	for _, msg := range req.Messages {
		// Rough estimate: ~4 chars per token
		inputTokens += len(msg.Content) / 4
	}

	// Estimate output tokens
	outputTokens := 1000 // Default estimate
	if req.MaxTokens != nil {
		outputTokens = *req.MaxTokens
	}

	return c.CalculateCost(req.Model, inputTokens, outputTokens)
}
