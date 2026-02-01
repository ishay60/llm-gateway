package analytics

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ishaymac/llm-gateway/internal/providers"
)

func TestCostTrackerCalculateCost(t *testing.T) {
	tracker := NewCostTracker()

	tests := []struct {
		model        string
		inputTokens  int
		outputTokens int
		wantCost     float64
	}{
		// GPT-4: $0.03/1k input, $0.06/1k output
		{"gpt-4", 1000, 1000, 0.09},
		{"gpt-4", 500, 500, 0.045},

		// GPT-3.5-turbo: $0.0005/1k input, $0.0015/1k output
		{"gpt-3.5-turbo", 1000, 1000, 0.002},
		{"gpt-3.5-turbo", 10000, 5000, 0.0125},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			cost := tracker.CalculateCost(tt.model, tt.inputTokens, tt.outputTokens)
			assert.InDelta(t, tt.wantCost, cost, 0.0001)
		})
	}
}

func TestCostTrackerAddAndGetCost(t *testing.T) {
	tracker := NewCostTracker()

	tracker.AddCost("user-1", 0.05)
	tracker.AddCost("user-1", 0.03)
	tracker.AddCost("user-2", 0.10)

	assert.InDelta(t, 0.08, tracker.GetCost("user-1"), 0.0001)
	assert.InDelta(t, 0.10, tracker.GetCost("user-2"), 0.0001)
	assert.Equal(t, 0.0, tracker.GetCost("user-3"))
}

func TestCostTrackerBudgetCheck(t *testing.T) {
	tracker := NewCostTracker()
	tracker.SetLimit("user-1", 10.0) // $10 limit

	// No error when under budget
	err := tracker.CheckBudget("user-1", 5.0)
	assert.NoError(t, err)

	// Warning when approaching limit
	tracker.AddCost("user-1", 8.5)
	err = tracker.CheckBudget("user-1", 0.5)
	assert.ErrorIs(t, err, ErrBudgetWarning)

	// Error when exceeding limit
	err = tracker.CheckBudget("user-1", 5.0)
	assert.ErrorIs(t, err, ErrBudgetExceeded)
}

func TestCostTrackerGetRemaining(t *testing.T) {
	tracker := NewCostTracker()
	tracker.SetLimit("user-1", 50.0)

	// Initial remaining should equal limit
	remaining := tracker.GetRemaining("user-1")
	assert.Equal(t, 50.0, remaining)

	// Add some cost
	tracker.AddCost("user-1", 15.0)
	remaining = tracker.GetRemaining("user-1")
	assert.Equal(t, 35.0, remaining)
}

func TestCostTrackerBreakdown(t *testing.T) {
	tracker := NewCostTracker()
	tracker.SetLimit("user-1", 100.0)
	tracker.AddCost("user-1", 75.0)

	breakdown := tracker.GetCostBreakdown("user-1")

	assert.Equal(t, "user-1", breakdown.UserID)
	assert.Equal(t, 75.0, breakdown.TotalCost)
	assert.Equal(t, 100.0, breakdown.BudgetLimit)
	assert.Equal(t, 25.0, breakdown.BudgetRemaining)
	assert.Equal(t, 75.0, breakdown.UsagePercent)
	assert.False(t, breakdown.AtRisk) // 75% is below 80% alert threshold
	assert.False(t, breakdown.Exceeded)

	// Add more cost to trigger at risk
	tracker.AddCost("user-1", 10.0)
	breakdown = tracker.GetCostBreakdown("user-1")
	assert.True(t, breakdown.AtRisk) // 85% is above 80%

	// Exceed budget
	tracker.AddCost("user-1", 20.0)
	breakdown = tracker.GetCostBreakdown("user-1")
	assert.True(t, breakdown.Exceeded)
}

func TestCostTrackerEstimateCost(t *testing.T) {
	tracker := NewCostTracker()

	req := &providers.ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []providers.Message{
			{Role: "user", Content: "This is a test message with some content."},
		},
	}

	cost := tracker.EstimateCost(req)
	assert.Greater(t, cost, 0.0)
}

func TestCostTrackerResetCost(t *testing.T) {
	tracker := NewCostTracker()

	tracker.AddCost("user-1", 50.0)
	tracker.AddCost("user-2", 30.0)

	assert.Equal(t, 50.0, tracker.GetCost("user-1"))

	tracker.ResetCost("user-1")
	assert.Equal(t, 0.0, tracker.GetCost("user-1"))
	assert.Equal(t, 30.0, tracker.GetCost("user-2"))
}

func TestCostTrackerResetAllCosts(t *testing.T) {
	tracker := NewCostTracker()

	tracker.AddCost("user-1", 50.0)
	tracker.AddCost("user-2", 30.0)

	tracker.ResetAllCosts()

	assert.Equal(t, 0.0, tracker.GetCost("user-1"))
	assert.Equal(t, 0.0, tracker.GetCost("user-2"))
}

func TestCostTrackerDefaultLimit(t *testing.T) {
	tracker := NewCostTracker()

	// Users without specific limit should use default
	limit := tracker.GetLimit("new-user")
	assert.Equal(t, 100.0, limit) // Default is $100
}
