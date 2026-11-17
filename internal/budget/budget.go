// Package budget enforces per-client spend limits that hold under concurrency and across
// several gateway instances (state in Redis).
//
// SKELETON: signatures and intended behaviour only. See docs/real-traffic-plan.md, step 4.
//
// What it replaces (internal/analytics/cost.go + internal/proxy/proxy.go):
//   - CheckBudget and AddCost are two separate calls, so N concurrent requests all pass the
//     check before any of them adds cost (check-then-act race) and the client overspends.
//   - Cost is added twice per request: proxy.go calls AddCost, then tracker.Log calls AddCost again.
//   - State is an in-process map: lost on restart, not shared between replicas, never reset.
//   - Streaming requests are never charged.
package budget

import (
	"context"
	"errors"
	"time"

	"github.com/go-redis/redis/v8"
)

var (
	// ErrBudgetExceeded means the reservation would take the client over its limit.
	ErrBudgetExceeded = errors.New("budget limit exceeded")
	// ErrNotImplemented marks skeleton code that still has to be written.
	ErrNotImplemented = errors.New("not implemented")
)

// Reservation is money held for one in-flight request.
// Units are micro-USD (decision D4).
type Reservation struct {
	ID          string // unique per request, e.g. the request ID
	ClientID    string
	Period      string // e.g. "2026-12" for a monthly budget
	EstimateMic int64
	CreatedAt   time.Time
}

// Enforcer is the contract the proxy uses. Flow per request:
//
//	r, err := Reserve(ctx, clientID, estimate)  // before calling any provider
//	... call provider (including retries/fallbacks) ...
//	Commit(ctx, r, actual)                     // on success: replace estimate with real cost
//	Release(ctx, r)                            // on failure before any tokens were billed
type Enforcer interface {
	// Reserve atomically checks spent+reserved+estimate <= limit and, only if so, adds estimate
	// to reserved. Returns ErrBudgetExceeded otherwise. Must be a single atomic step in Redis
	// (one Lua script), never GET-then-SET from Go.
	Reserve(ctx context.Context, clientID string, estimateMic int64) (Reservation, error)

	// Commit moves the reservation into spent using the actual cost (which may be higher or
	// lower than the estimate). Must be idempotent per Reservation.ID: a retried Commit after a
	// network error must not charge twice.
	Commit(ctx context.Context, r Reservation, actualMic int64) error

	// Release drops the reservation without charging. Idempotent per Reservation.ID.
	Release(ctx context.Context, r Reservation) error

	// Spent returns committed spend for the current period (for /gateway/v1/budget and the
	// budget_remaining gauge).
	Spent(ctx context.Context, clientID string) (int64, error)
}

// LimitFunc returns the budget for a client in micro-USD for the given period.
type LimitFunc func(clientID string) int64

// RedisEnforcer implements Enforcer on Redis.
//
// TODO(ishay) design notes to settle before coding (see plan, decisions D2-D4):
//   - key layout, e.g. budget:{clientID}:{period}:spent / :reserved, plus a set or hash of
//     open reservation IDs so a crashed instance's reservations can expire (TTL) instead of
//     holding money forever
//   - failure policy when Redis is down: recommended fail-closed for budgets (money)
//   - period boundary: a reservation made in November and committed in December
type RedisEnforcer struct {
	rdb   *redis.Client
	limit LimitFunc
	now   func() time.Time // injectable clock for tests
	// reservationTTL bounds how long an un-committed reservation holds money.
	reservationTTL time.Duration
}

// NewRedisEnforcer wires dependencies. now may be nil (defaults to time.Now).
func NewRedisEnforcer(rdb *redis.Client, limit LimitFunc, reservationTTL time.Duration, now func() time.Time) *RedisEnforcer {
	if now == nil {
		now = time.Now
	}
	return &RedisEnforcer{rdb: rdb, limit: limit, now: now, reservationTTL: reservationTTL}
}

// Period returns the budget period label for t (e.g. "2026-12", UTC).
//
// TODO(ishay): implement; decide monthly vs rolling 30 days and write the reason down.
func (e *RedisEnforcer) Period(t time.Time) string {
	return ""
}

// Reserve implements Enforcer. TODO(ishay): one Lua script via EVALSHA; see plan step 4.
func (e *RedisEnforcer) Reserve(ctx context.Context, clientID string, estimateMic int64) (Reservation, error) {
	return Reservation{}, ErrNotImplemented
}

// Commit implements Enforcer. TODO(ishay).
func (e *RedisEnforcer) Commit(ctx context.Context, r Reservation, actualMic int64) error {
	return ErrNotImplemented
}

// Release implements Enforcer. TODO(ishay).
func (e *RedisEnforcer) Release(ctx context.Context, r Reservation) error {
	return ErrNotImplemented
}

// Spent implements Enforcer. TODO(ishay).
func (e *RedisEnforcer) Spent(ctx context.Context, clientID string) (int64, error) {
	return 0, ErrNotImplemented
}

// EstimateMic estimates the worst-case cost of a request before it runs:
// prompt tokens (count them, do not use len/4) at input price + max_tokens at output price.
// If max_tokens is unset, use the model's configured cap, not a constant 1000.
//
// TODO(ishay): implement; pkg/tokenizer already exists but is not used anywhere yet.
func EstimateMic(promptTokens, maxOutputTokens int, inputMicPer1k, outputMicPer1k int64) int64 {
	return 0
}
