//go:build integration
// +build integration

package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ishaymac/llm-gateway/internal/routing"
)

func TestCircuitBreakerClosed(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Circuit should start closed
	assert.Equal(t, routing.StateClosed, cb.State())
	assert.True(t, cb.Allow())
}

func TestCircuitBreakerOpens(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Record failures to open circuit
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure()

	// Circuit should now be open
	assert.Equal(t, routing.StateOpen, cb.State())
	assert.False(t, cb.Allow())
}

func TestCircuitBreakerHalfOpen(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Open the circuit
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure()

	assert.Equal(t, routing.StateOpen, cb.State())

	// Wait for timeout
	time.Sleep(150 * time.Millisecond)

	// Should transition to half-open
	assert.True(t, cb.Allow())
	assert.Equal(t, routing.StateHalfOpen, cb.State())
}

func TestCircuitBreakerRecovery(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Open the circuit
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure()

	// Wait for timeout
	time.Sleep(150 * time.Millisecond)

	// Allow transitions to half-open
	cb.Allow()

	// Record successes to close
	cb.RecordSuccess()
	cb.RecordSuccess()

	// Circuit should be closed again
	assert.Equal(t, routing.StateClosed, cb.State())
}

func TestCircuitBreakerHalfOpenFailure(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Open the circuit
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure()

	// Wait for timeout
	time.Sleep(150 * time.Millisecond)

	// Allow transitions to half-open
	cb.Allow()
	assert.Equal(t, routing.StateHalfOpen, cb.State())

	// Failure in half-open should reopen
	cb.RecordFailure()
	assert.Equal(t, routing.StateOpen, cb.State())
}

func TestCircuitBreakerReset(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	// Open the circuit
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordFailure()

	assert.Equal(t, routing.StateOpen, cb.State())

	// Reset should close
	cb.Reset()
	assert.Equal(t, routing.StateClosed, cb.State())
}

func TestCircuitBreakerStats(t *testing.T) {
	cb := routing.NewCircuitBreaker(routing.CircuitBreakerConfig{
		FailureThreshold: 3,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
	})

	cb.RecordFailure()
	cb.RecordFailure()

	stats := cb.Stats()
	assert.Equal(t, "closed", stats.State)
	assert.Equal(t, 2, stats.FailureCount)
}
