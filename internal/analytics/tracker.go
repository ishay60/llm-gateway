package analytics

import (
	"context"
	"sync"
	"time"

	"github.com/ishaymac/llm-gateway/internal/providers"
)

// RequestLog represents a logged request
type RequestLog struct {
	ID            string                 `json:"id"`
	Timestamp     time.Time              `json:"timestamp"`
	UserID        string                 `json:"user_id,omitempty"`
	OrgID         string                 `json:"org_id,omitempty"`
	Provider      string                 `json:"provider"`
	Model         string                 `json:"model"`
	InputTokens   int                    `json:"input_tokens"`
	OutputTokens  int                    `json:"output_tokens"`
	LatencyMS     float64                `json:"latency_ms"`
	Cost          float64                `json:"cost"`
	Cached        bool                   `json:"cached"`
	Status        string                 `json:"status"`
	ErrorMessage  string                 `json:"error_message,omitempty"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// Tracker tracks analytics and request logs
type Tracker struct {
	mu          sync.RWMutex
	logs        []RequestLog
	maxLogs     int
	costTracker *CostTracker
}

// NewTracker creates a new analytics tracker
func NewTracker(maxLogs int) *Tracker {
	if maxLogs == 0 {
		maxLogs = 10000
	}
	return &Tracker{
		logs:        make([]RequestLog, 0, maxLogs),
		maxLogs:     maxLogs,
		costTracker: NewCostTracker(),
	}
}

// Log logs a request
func (t *Tracker) Log(log RequestLog) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Enforce max logs (circular buffer behavior)
	if len(t.logs) >= t.maxLogs {
		t.logs = t.logs[1:]
	}
	t.logs = append(t.logs, log)

	// Track cost
	if log.UserID != "" {
		t.costTracker.AddCost(log.UserID, log.Cost)
	}
}

// GetLogs returns recent request logs
func (t *Tracker) GetLogs(limit int) []RequestLog {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if limit <= 0 || limit > len(t.logs) {
		limit = len(t.logs)
	}

	// Return most recent logs
	start := len(t.logs) - limit
	result := make([]RequestLog, limit)
	copy(result, t.logs[start:])

	return result
}

// GetLogsByUser returns logs for a specific user
func (t *Tracker) GetLogsByUser(userID string, limit int) []RequestLog {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var result []RequestLog
	for i := len(t.logs) - 1; i >= 0 && len(result) < limit; i-- {
		if t.logs[i].UserID == userID {
			result = append(result, t.logs[i])
		}
	}

	return result
}

// GetUsageStats returns usage statistics
func (t *Tracker) GetUsageStats(since time.Time) UsageStats {
	t.mu.RLock()
	defer t.mu.RUnlock()

	stats := UsageStats{
		ByProvider: make(map[string]ProviderStats),
		ByModel:    make(map[string]ModelStats),
	}

	for _, log := range t.logs {
		if log.Timestamp.Before(since) {
			continue
		}

		stats.TotalRequests++
		stats.TotalInputTokens += log.InputTokens
		stats.TotalOutputTokens += log.OutputTokens
		stats.TotalCost += log.Cost

		if log.Status == "success" {
			stats.SuccessfulRequests++
		}
		if log.Cached {
			stats.CachedRequests++
		}

		// By provider
		ps := stats.ByProvider[log.Provider]
		ps.Requests++
		ps.InputTokens += log.InputTokens
		ps.OutputTokens += log.OutputTokens
		ps.Cost += log.Cost
		stats.ByProvider[log.Provider] = ps

		// By model
		ms := stats.ByModel[log.Model]
		ms.Requests++
		ms.InputTokens += log.InputTokens
		ms.OutputTokens += log.OutputTokens
		ms.Cost += log.Cost
		stats.ByModel[log.Model] = ms
	}

	if stats.TotalRequests > 0 {
		stats.AverageLatencyMS = stats.TotalLatencyMS / float64(stats.TotalRequests)
		stats.CacheHitRate = float64(stats.CachedRequests) / float64(stats.TotalRequests)
	}

	return stats
}

// GetCostTracker returns the cost tracker
func (t *Tracker) GetCostTracker() *CostTracker {
	return t.costTracker
}

// UsageStats holds aggregated usage statistics
type UsageStats struct {
	TotalRequests      int                    `json:"total_requests"`
	SuccessfulRequests int                    `json:"successful_requests"`
	CachedRequests     int                    `json:"cached_requests"`
	TotalInputTokens   int                    `json:"total_input_tokens"`
	TotalOutputTokens  int                    `json:"total_output_tokens"`
	TotalCost          float64                `json:"total_cost"`
	TotalLatencyMS     float64                `json:"total_latency_ms"`
	AverageLatencyMS   float64                `json:"average_latency_ms"`
	CacheHitRate       float64                `json:"cache_hit_rate"`
	ByProvider         map[string]ProviderStats `json:"by_provider"`
	ByModel            map[string]ModelStats    `json:"by_model"`
}

// ProviderStats holds provider-specific statistics
type ProviderStats struct {
	Requests     int     `json:"requests"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	Cost         float64 `json:"cost"`
}

// ModelStats holds model-specific statistics
type ModelStats struct {
	Requests     int     `json:"requests"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	Cost         float64 `json:"cost"`
}

// CreateLog creates a request log from a response
func CreateLog(
	id string,
	userID string,
	req *providers.ChatCompletionRequest,
	resp *providers.ChatCompletionResponse,
	latencyMS float64,
	cost float64,
	err error,
) RequestLog {
	log := RequestLog{
		ID:        id,
		Timestamp: time.Now(),
		UserID:    userID,
		Model:     req.Model,
		LatencyMS: latencyMS,
		Cost:      cost,
	}

	if resp != nil {
		log.Provider = resp.Provider
		log.InputTokens = resp.Usage.PromptTokens
		log.OutputTokens = resp.Usage.CompletionTokens
		log.Cached = resp.CachedResult
		log.Status = "success"
	}

	if err != nil {
		log.Status = "error"
		log.ErrorMessage = err.Error()
	}

	if req.GatewayOptions != nil && req.GatewayOptions.BudgetID != "" {
		log.Metadata = map[string]interface{}{
			"budget_id": req.GatewayOptions.BudgetID,
		}
	}

	return log
}

// QueryOptions holds options for querying logs
type QueryOptions struct {
	UserID    string
	Provider  string
	Model     string
	Since     time.Time
	Until     time.Time
	Limit     int
	Offset    int
	Status    string
}

// Query queries logs with options
func (t *Tracker) Query(ctx context.Context, opts QueryOptions) []RequestLog {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var result []RequestLog
	skipped := 0

	for i := len(t.logs) - 1; i >= 0; i-- {
		log := t.logs[i]

		// Apply filters
		if opts.UserID != "" && log.UserID != opts.UserID {
			continue
		}
		if opts.Provider != "" && log.Provider != opts.Provider {
			continue
		}
		if opts.Model != "" && log.Model != opts.Model {
			continue
		}
		if !opts.Since.IsZero() && log.Timestamp.Before(opts.Since) {
			continue
		}
		if !opts.Until.IsZero() && log.Timestamp.After(opts.Until) {
			continue
		}
		if opts.Status != "" && log.Status != opts.Status {
			continue
		}

		// Apply offset
		if skipped < opts.Offset {
			skipped++
			continue
		}

		result = append(result, log)

		// Apply limit
		if opts.Limit > 0 && len(result) >= opts.Limit {
			break
		}
	}

	return result
}
