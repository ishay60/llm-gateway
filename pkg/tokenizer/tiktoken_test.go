package tokenizer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		text     string
		expected int
	}{
		{"Hello, world!", 3},
		{"This is a longer sentence with more words.", 10},
		{"", 0},
		{"a", 0}, // Less than 4 chars
	}

	for _, tt := range tests {
		result := EstimateTokens(tt.text)
		assert.Equal(t, tt.expected, result, "text: %s", tt.text)
	}
}

func TestEstimateMessageTokens(t *testing.T) {
	messages := []Message{
		{Role: "system", Content: "You are a helpful assistant."},
		{Role: "user", Content: "Hello, how are you?"},
	}

	tokens := EstimateMessageTokens(messages)
	assert.Greater(t, tokens, 0)
}

func TestGetModelTokenLimit(t *testing.T) {
	tests := []struct {
		model    string
		expected int
	}{
		{"gpt-4", 8192},
		{"gpt-4-32k", 32768},
		{"gpt-4-turbo", 128000},
		{"gpt-3.5-turbo", 16385},
		{"claude-3-opus", 200000},
		{"claude-3-sonnet", 200000},
		{"command", 4096},
		{"command-r", 128000},
		{"unknown-model", 4096}, // Default
	}

	for _, tt := range tests {
		result := GetModelTokenLimit(tt.model)
		assert.Equal(t, tt.expected, result, "model: %s", tt.model)
	}
}
