package routing

import "testing"

// Guarantees for step 5. Use fake providers (in-package structs implementing providers.Provider)
// that return scripted errors; never a real HTTP provider.

func TestClassify_ClientErrorsDoNotRetryOrFallback(t *testing.T) {
	t.Skip("TODO: 400/401/403/404/422 -> OutcomeFail")
}

func TestClassify_TransientErrorsRetrySameProvider(t *testing.T) {
	t.Skip("TODO: 429, 500, 502, 503, 504, attempt deadline exceeded -> OutcomeRetrySame")
}

func TestClassify_CallerCancelIsFailNotRetry(t *testing.T) {
	t.Skip("TODO: caller ctx cancelled -> OutcomeFail, and the breaker is not charged a failure")
}

func TestExecute_TotalAttemptsAreBoundedNotMultiplied(t *testing.T) {
	t.Skip("TODO: 3 steps all failing with 503, MaxAttempts=2 each, MaxTotalAttempts=4 -> exactly 4 calls")
}

func TestExecute_FallsBackAfterRetriesExhausted(t *testing.T) {
	t.Skip("TODO: primary 503 twice, fallback 200 -> response from fallback; Attempts shows 3 entries")
}

func TestExecute_DoesNotMutateCallerRequest(t *testing.T) {
	t.Skip("TODO: req.Model is unchanged after a successful fallback (regression for router.go)")
}

func TestExecute_PerAttemptTimeoutThenRetry(t *testing.T) {
	t.Skip("TODO: provider sleeps past AttemptTimeout once, then answers; request succeeds on attempt 2")
}

func TestExecute_RespectsRetryAfterOn429(t *testing.T) {
	t.Skip("TODO: 429 with Retry-After: 1 -> next attempt not before 1s (fake sleep records duration)")
}

func TestExecute_StopsAtTotalTimeout(t *testing.T) {
	t.Skip("TODO: slow providers; returns within TotalTimeout + small margin")
}

func TestExecuteStream_FallbackOnlyBeforeFirstChunk(t *testing.T) {
	t.Skip("TODO: primary fails before first chunk -> fallback serves; fails after first chunk -> SSE error, no fallback")
}

func TestCircuitBreaker_HalfOpenAllowsSingleProbe(t *testing.T) {
	t.Skip("TODO: after open timeout, 100 concurrent Allow() calls -> exactly 1 true until the probe reports")
}

func TestCircuitBreaker_ClientErrorsDoNotOpenBreaker(t *testing.T) {
	t.Skip("TODO: 10 consecutive 400s leave the breaker closed")
}
