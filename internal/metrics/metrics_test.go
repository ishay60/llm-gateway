package metrics

import "testing"

// Guarantees for step 7. Precondition: NewMetrics must take a prometheus.Registerer
// (promauto.With(reg)) instead of registering on the global default registry; today a second
// NewMetrics call panics with "duplicate metrics collector registration attempted", which is
// why tests/integration fails as soon as a second test builds a server.

func TestNewMetrics_TwoInstancesWithSeparateRegistriesDoNotPanic(t *testing.T) {
	t.Skip("TODO: NewMetrics(ns, prometheus.NewRegistry()) twice -> no panic")
}

func TestCostMetric_LabelIsClientIDNeverAPIKey(t *testing.T) {
	t.Skip("TODO: after one request, no metric label value equals the bearer token; client_id label present")
}

func TestFallbackAndRetryCountersAreRecorded(t *testing.T) {
	t.Skip("TODO: a request that retries once and falls back once increments retries_total and fallbacks_total once each")
}

func TestRequestsTotal_HasStatusClassLabel(t *testing.T) {
	t.Skip("TODO: status label distinguishes ok / client_error / rate_limited / budget_exceeded / upstream_error / timeout")
}

func TestInFlightGaugeReturnsToZero(t *testing.T) {
	t.Skip("TODO: after 100 concurrent requests finish (success and failure), requests_active == 0")
}

func TestLabelCardinalityIsBounded(t *testing.T) {
	t.Skip("TODO: model label uses the configured gateway model name, not the provider's dated model string")
}
