package metrics

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics holds all Prometheus metrics for the gateway
type Metrics struct {
	// Request metrics
	RequestsTotal   *prometheus.CounterVec
	RequestDuration *prometheus.HistogramVec
	RequestsActive  *prometheus.GaugeVec

	// Token metrics
	TokensTotal *prometheus.CounterVec

	// Cost metrics
	CostTotal       *prometheus.CounterVec
	BudgetRemaining *prometheus.GaugeVec

	// Cache metrics
	CacheHitsTotal   *prometheus.CounterVec
	CacheMissesTotal prometheus.Counter
	CacheLatency     prometheus.Histogram

	// Reliability metrics
	FallbacksTotal      *prometheus.CounterVec
	RetriesTotal        *prometheus.CounterVec
	CircuitBreakerState *prometheus.GaugeVec

	// Provider metrics
	ProviderLatency *prometheus.HistogramVec
	ProviderErrors  *prometheus.CounterVec
	ProviderHealth  *prometheus.GaugeVec

	// Rate limiting metrics
	RateLimitHits *prometheus.CounterVec
}

var (
	instancesMu sync.Mutex
	instances   = map[string]*Metrics{}
)

// NewMetrics creates and registers all metrics. Collectors are registered
// on the default Prometheus registry, which rejects duplicates, so repeated
// calls with the same namespace return the instance created by the first.
func NewMetrics(namespace string) *Metrics {
	if namespace == "" {
		namespace = "llm_gateway"
	}

	instancesMu.Lock()
	defer instancesMu.Unlock()
	if existing, ok := instances[namespace]; ok {
		return existing
	}

	m := &Metrics{
		// Request metrics
		RequestsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "requests_total",
				Help:      "Total number of requests",
			},
			[]string{"provider", "model", "status"},
		),
		RequestDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Name:      "request_duration_seconds",
				Help:      "Request duration in seconds",
				Buckets:   []float64{0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120},
			},
			[]string{"provider", "model"},
		),
		RequestsActive: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: namespace,
				Name:      "requests_active",
				Help:      "Number of active requests",
			},
			[]string{"provider"},
		),

		// Token metrics
		TokensTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "tokens_total",
				Help:      "Total number of tokens processed",
			},
			[]string{"provider", "model", "type"},
		),

		// Cost metrics
		CostTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "cost_dollars",
				Help:      "Total cost in dollars",
			},
			[]string{"provider", "model", "user"},
		),
		BudgetRemaining: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: namespace,
				Name:      "budget_remaining",
				Help:      "Remaining budget in dollars",
			},
			[]string{"user"},
		),

		// Cache metrics
		CacheHitsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "cache_hits_total",
				Help:      "Total number of cache hits",
			},
			[]string{"type"},
		),
		CacheMissesTotal: promauto.NewCounter(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "cache_misses_total",
				Help:      "Total number of cache misses",
			},
		),
		CacheLatency: promauto.NewHistogram(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Name:      "cache_latency_seconds",
				Help:      "Cache operation latency in seconds",
				Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25},
			},
		),

		// Reliability metrics
		FallbacksTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "fallbacks_total",
				Help:      "Total number of fallbacks",
			},
			[]string{"from_provider", "to_provider"},
		),
		RetriesTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "retries_total",
				Help:      "Total number of retries",
			},
			[]string{"provider"},
		),
		CircuitBreakerState: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: namespace,
				Name:      "circuit_breaker_state",
				Help:      "Circuit breaker state (0=closed, 1=open, 2=half-open)",
			},
			[]string{"provider"},
		),

		// Provider metrics
		ProviderLatency: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: namespace,
				Name:      "provider_latency_seconds",
				Help:      "Provider response latency in seconds",
				Buckets:   []float64{0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
			},
			[]string{"provider"},
		),
		ProviderErrors: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "provider_errors_total",
				Help:      "Total number of provider errors",
			},
			[]string{"provider", "error_type"},
		),
		ProviderHealth: promauto.NewGaugeVec(
			prometheus.GaugeOpts{
				Namespace: namespace,
				Name:      "provider_health",
				Help:      "Provider health status (1=healthy, 0=unhealthy)",
			},
			[]string{"provider"},
		),

		// Rate limiting metrics
		RateLimitHits: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: namespace,
				Name:      "rate_limit_hits_total",
				Help:      "Total number of rate limit hits",
			},
			[]string{"user", "limit_type"},
		),
	}

	instances[namespace] = m
	return m
}

// RecordRequest records a completed request
func (m *Metrics) RecordRequest(provider, model, status string, duration float64) {
	m.RequestsTotal.WithLabelValues(provider, model, status).Inc()
	m.RequestDuration.WithLabelValues(provider, model).Observe(duration)
}

// RecordTokens records token usage
func (m *Metrics) RecordTokens(provider, model string, inputTokens, outputTokens int) {
	m.TokensTotal.WithLabelValues(provider, model, "input").Add(float64(inputTokens))
	m.TokensTotal.WithLabelValues(provider, model, "output").Add(float64(outputTokens))
}

// RecordCost records cost
func (m *Metrics) RecordCost(provider, model, user string, cost float64) {
	m.CostTotal.WithLabelValues(provider, model, user).Add(cost)
}

// RecordCacheHit records a cache hit
func (m *Metrics) RecordCacheHit(cacheType string) {
	m.CacheHitsTotal.WithLabelValues(cacheType).Inc()
}

// RecordCacheMiss records a cache miss
func (m *Metrics) RecordCacheMiss() {
	m.CacheMissesTotal.Inc()
}

// RecordFallback records a fallback
func (m *Metrics) RecordFallback(fromProvider, toProvider string) {
	m.FallbacksTotal.WithLabelValues(fromProvider, toProvider).Inc()
}

// RecordRetry records a retry
func (m *Metrics) RecordRetry(provider string) {
	m.RetriesTotal.WithLabelValues(provider).Inc()
}

// SetCircuitBreakerState sets the circuit breaker state
func (m *Metrics) SetCircuitBreakerState(provider string, state int) {
	m.CircuitBreakerState.WithLabelValues(provider).Set(float64(state))
}

// RecordProviderLatency records provider latency
func (m *Metrics) RecordProviderLatency(provider string, duration float64) {
	m.ProviderLatency.WithLabelValues(provider).Observe(duration)
}

// RecordProviderError records a provider error
func (m *Metrics) RecordProviderError(provider, errorType string) {
	m.ProviderErrors.WithLabelValues(provider, errorType).Inc()
}

// SetProviderHealth sets the provider health status
func (m *Metrics) SetProviderHealth(provider string, healthy bool) {
	val := 0.0
	if healthy {
		val = 1.0
	}
	m.ProviderHealth.WithLabelValues(provider).Set(val)
}

// RecordRateLimitHit records a rate limit hit
func (m *Metrics) RecordRateLimitHit(user, limitType string) {
	m.RateLimitHits.WithLabelValues(user, limitType).Inc()
}

// IncrementActiveRequests increments the active request count
func (m *Metrics) IncrementActiveRequests(provider string) {
	m.RequestsActive.WithLabelValues(provider).Inc()
}

// DecrementActiveRequests decrements the active request count
func (m *Metrics) DecrementActiveRequests(provider string) {
	m.RequestsActive.WithLabelValues(provider).Dec()
}

// UpdateBudgetRemaining updates the remaining budget
func (m *Metrics) UpdateBudgetRemaining(user string, remaining float64) {
	m.BudgetRemaining.WithLabelValues(user).Set(remaining)
}
