package budget

import "testing"

// Guarantees for step 4. Tests that need Redis should skip when REDIS_ADDRESS is unset
// (CI already starts a redis:7-alpine service and sets REDIS_ADDRESS=localhost:6379).

func TestReserve_RejectsWhenEstimateWouldExceedLimit(t *testing.T) {
	t.Skip("TODO: limit 1_000_000, spent 900_000, Reserve(200_000) returns ErrBudgetExceeded and changes nothing")
}

func TestReserve_ConcurrentRequestsNeverOverspend(t *testing.T) {
	t.Skip("TODO: limit fits exactly 50 reservations; 200 goroutines Reserve at once; exactly 50 succeed")
}

func TestReserve_TwoEnforcersSharingRedisNeverOverspend(t *testing.T) {
	t.Skip("TODO: same as above with two RedisEnforcer values (simulates two gateway replicas)")
}

func TestCommit_ChargesActualNotEstimate(t *testing.T) {
	t.Skip("TODO: reserve 500, commit 120; Spent == 120 and reserved returns to 0")
}

func TestCommit_IsIdempotentPerReservationID(t *testing.T) {
	t.Skip("TODO: calling Commit twice with the same Reservation charges once")
}

func TestRelease_FreesReservedAmount(t *testing.T) {
	t.Skip("TODO: after Release, a Reserve that previously failed now succeeds")
}

func TestReservation_ExpiresIfNeverCommitted(t *testing.T) {
	t.Skip("TODO: with reservationTTL elapsed (fake clock), held money is returned")
}

func TestPeriod_RollsOverAtUTCMonthBoundary(t *testing.T) {
	t.Skip("TODO: 2026-11-30T23:59:59Z and 2026-12-01T00:00:00Z map to different periods")
}

func TestEstimateMic_UsesMaxTokensOrModelCap(t *testing.T) {
	t.Skip("TODO: nil max_tokens uses the model cap; result is an upper bound of the real cost")
}

func TestProxy_ChargesEachRequestExactlyOnce(t *testing.T) {
	t.Skip("TODO: regression for the double AddCost in proxy.go + tracker.Log; one request -> one charge")
}

func TestProxy_StreamingRequestIsCharged(t *testing.T) {
	t.Skip("TODO: a completed stream commits its usage; a stream cancelled mid-way commits what was billed")
}
