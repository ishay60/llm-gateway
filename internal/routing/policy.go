package routing

// SKELETON: per-provider timeout / retry / fallback policy. See docs/real-traffic-plan.md, step 5.
//
// What it replaces (router.go, retry.go, proxy.go):
//   - proxy.go wraps the WHOLE Router.Route (primary + every fallback) in Retrier.DoWithResult,
//     so attempts multiply: up to (MaxRetries+1) x (1+len(fallbacks)) provider calls per request.
//   - Router.tryProvider computes shouldFallback(err) and then returns err on both branches, so
//     every error falls back, including 400 invalid request and "provider not found".
//   - Route mutates req.Model; after a successful fallback the cache stores under a different key
//     than it looked up, and the request log records the fallback model as the requested one.
//   - Per-attempt timeout is only http.Client.Timeout, which also covers reading the body, so it
//     cuts long streams (see plan, "Docs checked").
//   - GatewayOptions.TimeoutMS / RetryCount and providers.*.max_retries are parsed but unused.
//   - Circuit breaker: half-open lets every concurrent request through (no single probe), and
//     client errors (4xx) and context cancellation count as provider failures.

import (
	"context"
	"errors"
	"time"

	"github.com/ishay60/llm-gateway/internal/providers"
)

// ErrNotImplemented marks skeleton code that still has to be written.
var ErrNotImplemented = errors.New("not implemented")

// Outcome is what the executor does after one attempt.
type Outcome int

const (
	OutcomeSuccess   Outcome = iota
	OutcomeRetrySame         // transient: 429 (respect Retry-After), 500/502/503/504, attempt timeout, connection reset
	OutcomeFallback          // this provider cannot serve it now: circuit open, retries exhausted, provider reports overload
	OutcomeFail              // caller's fault or final: 400/401/403/404/422, caller context cancelled
)

// Classify maps an attempt error to an Outcome.
//
// TODO(ishay): implement. Rules to decide and test:
//   - errors.Is(err, context.Canceled) where the CALLER's ctx is done -> OutcomeFail (client left)
//   - per-attempt deadline exceeded while caller ctx is alive -> OutcomeRetrySame
//   - *providers.ProviderError by StatusCode; ErrProviderUnavailable (breaker open) -> OutcomeFallback
//   - ErrProviderNotFound -> OutcomeFail (config bug; do not hide it behind a fallback)
func Classify(callerCtx context.Context, err error) Outcome {
	return OutcomeFail
}

// BackoffConfig is exponential backoff with full jitter, capped.
type BackoffConfig struct {
	Initial time.Duration
	Max     time.Duration
	Factor  float64
}

// ProviderPolicy is configured per provider (config: providers.<name>.policy).
type ProviderPolicy struct {
	// MaxAttempts on this provider before moving to the next step (1 = no retry).
	MaxAttempts int
	// AttemptTimeout bounds one non-streaming call, or time-to-first-byte for a stream.
	AttemptTimeout time.Duration
	Backoff        BackoffConfig
}

// Step is one entry of the route: provider + provider-specific model name.
type Step struct {
	Provider string
	Model    string
}

// Attempt records one provider call; returned to the proxy for metrics and logs
// (retries_total, fallbacks_total, attempts per request).
type Attempt struct {
	Step     Step
	Number   int // 1-based within the step
	Duration time.Duration
	Err      error
	Outcome  Outcome
}

// Executor runs a request through its route under a global budget.
type Executor struct {
	router   *Router
	policies map[string]ProviderPolicy

	// MaxTotalAttempts caps provider calls per request across all steps.
	MaxTotalAttempts int
	// TotalTimeout caps wall time per request (the caller's ctx may be shorter).
	TotalTimeout time.Duration

	// TODO(ishay): when Execute sleeps between retries, add an injectable
	// sleep func(ctx context.Context, d time.Duration) error field here for tests.
}

// NewExecutor wires the executor. TODO(ishay): read policies from config.
func NewExecutor(r *Router, policies map[string]ProviderPolicy, maxTotalAttempts int, totalTimeout time.Duration) *Executor {
	return &Executor{router: r, policies: policies, MaxTotalAttempts: maxTotalAttempts, TotalTimeout: totalTimeout}
}

// Plan resolves the ordered steps for a request (primary, then fallbacks) WITHOUT mutating req.
//
// TODO(ishay): reuse Router.resolveModel / getFallbackChain; dedupe steps; drop steps whose
// provider is not registered (and count that in a metric).
func (e *Executor) Plan(req *providers.ChatCompletionRequest) ([]Step, error) {
	return nil, ErrNotImplemented
}

// Execute runs a non-streaming request.
//
// Intended behaviour:
//   - for each step: up to policy.MaxAttempts attempts, each with its own context.WithTimeout
//     derived from the caller ctx; copy req per attempt and set Model = step.Model
//   - after each attempt: Classify; RetrySame -> backoff (or Retry-After) then retry same step;
//     Fallback -> next step; Fail -> stop and return the error; Success -> return
//   - stop when MaxTotalAttempts or TotalTimeout is hit; return the last meaningful error
//   - record circuit breaker success/failure only for provider-side outcomes
//
// TODO(ishay): implement.
func (e *Executor) Execute(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, []Attempt, error) {
	return nil, nil, ErrNotImplemented
}

// ExecuteStream opens a stream with the same rules, but retries/fallbacks are only allowed
// until the first chunk has been forwarded to the client (decision D6). After that, an upstream
// error ends the stream with an SSE error event; it is never silently restarted on another
// provider (the client would see duplicated or mixed text).
//
// AttemptTimeout here means time-to-first-chunk. After the first chunk, a separate idle timeout
// (no chunk for N seconds) applies, not a total-duration timeout.
//
// TODO(ishay): implement. Return a stream that exposes which Step served it, so metrics stop
// using provider="unknown" (proxy.go trackedStream).
func (e *Executor) ExecuteStream(ctx context.Context, req *providers.ChatCompletionRequest) (providers.ChatCompletionStream, []Attempt, error) {
	return nil, nil, ErrNotImplemented
}
