package tokenizer

import (
	"sync"

	"github.com/pkoukk/tiktoken-go"
)

// Tokenizer provides token counting functionality
type Tokenizer struct {
	mu        sync.RWMutex
	encodings map[string]*tiktoken.Tiktoken
}

// NewTokenizer creates a new tokenizer
func NewTokenizer() *Tokenizer {
	return &Tokenizer{
		encodings: make(map[string]*tiktoken.Tiktoken),
	}
}

// CountTokens counts the number of tokens in a string for a given model
func (t *Tokenizer) CountTokens(text string, model string) (int, error) {
	encoding, err := t.getEncoding(model)
	if err != nil {
		return 0, err
	}

	tokens := encoding.Encode(text, nil, nil)
	return len(tokens), nil
}

// CountMessageTokens counts tokens for chat messages (OpenAI format)
func (t *Tokenizer) CountMessageTokens(messages []Message, model string) (int, error) {
	encoding, err := t.getEncoding(model)
	if err != nil {
		return 0, err
	}

	// Token overhead per message varies by model
	tokensPerMessage := 3 // Default for gpt-3.5-turbo and gpt-4
	tokensPerName := 1

	if model == "gpt-3.5-turbo-0301" {
		tokensPerMessage = 4
		tokensPerName = -1
	}

	numTokens := 0
	for _, msg := range messages {
		numTokens += tokensPerMessage
		numTokens += len(encoding.Encode(msg.Role, nil, nil))
		numTokens += len(encoding.Encode(msg.Content, nil, nil))
		if msg.Name != "" {
			numTokens += len(encoding.Encode(msg.Name, nil, nil))
			numTokens += tokensPerName
		}
	}

	numTokens += 3 // Every reply is primed with <|start|>assistant<|message|>

	return numTokens, nil
}

// Message represents a chat message for token counting
type Message struct {
	Role    string
	Content string
	Name    string
}

func (t *Tokenizer) getEncoding(model string) (*tiktoken.Tiktoken, error) {
	t.mu.RLock()
	if enc, ok := t.encodings[model]; ok {
		t.mu.RUnlock()
		return enc, nil
	}
	t.mu.RUnlock()

	t.mu.Lock()
	defer t.mu.Unlock()

	// Double check after acquiring write lock
	if enc, ok := t.encodings[model]; ok {
		return enc, nil
	}

	// Get encoding for model
	encoding, err := tiktoken.EncodingForModel(model)
	if err != nil {
		// Fall back to cl100k_base for unknown models
		encoding, err = tiktoken.GetEncoding("cl100k_base")
		if err != nil {
			return nil, err
		}
	}

	t.encodings[model] = encoding
	return encoding, nil
}

// EstimateTokens provides a rough estimate of tokens without using tiktoken
// Useful for quick estimates when exact count is not needed
func EstimateTokens(text string) int {
	// Rough estimate: ~4 characters per token for English text
	return len(text) / 4
}

// EstimateMessageTokens estimates tokens for messages
func EstimateMessageTokens(messages []Message) int {
	total := 0
	for _, msg := range messages {
		total += EstimateTokens(msg.Content)
		total += 4 // Overhead per message
	}
	total += 3 // Reply priming
	return total
}

// GetModelTokenLimit returns the maximum context length for a model
func GetModelTokenLimit(model string) int {
	limits := map[string]int{
		// OpenAI models
		"gpt-4":             8192,
		"gpt-4-32k":         32768,
		"gpt-4-turbo":       128000,
		"gpt-4o":            128000,
		"gpt-3.5-turbo":     16385,
		"gpt-3.5-turbo-16k": 16385,

		// Anthropic models
		"claude-3-opus":     200000,
		"claude-3-sonnet":   200000,
		"claude-3-haiku":    200000,
		"claude-3-5-sonnet": 200000,

		// Cohere models
		"command":        4096,
		"command-r":      128000,
		"command-r-plus": 128000,
	}

	if limit, ok := limits[model]; ok {
		return limit
	}

	return 4096 // Default limit
}
