package providers

import (
	"context"
	"errors"
	"io"
)

// Common errors
var (
	ErrProviderNotFound    = errors.New("provider not found")
	ErrProviderUnavailable = errors.New("provider unavailable")
	ErrRateLimited         = errors.New("rate limited")
	ErrInvalidAPIKey       = errors.New("invalid API key")
	ErrModelNotSupported   = errors.New("model not supported")
	ErrContextCanceled     = errors.New("context canceled")
)

// Provider defines the interface for LLM providers
type Provider interface {
	// Name returns the provider name
	Name() string

	// ChatCompletion sends a chat completion request
	ChatCompletion(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error)

	// ChatCompletionStream sends a streaming chat completion request
	ChatCompletionStream(ctx context.Context, req *ChatCompletionRequest) (ChatCompletionStream, error)

	// SupportsModel checks if the provider supports a given model
	SupportsModel(model string) bool

	// Health checks provider health
	Health(ctx context.Context) error
}

// ChatCompletionRequest represents a unified chat completion request
type ChatCompletionRequest struct {
	Model       string     `json:"model"`
	Messages    []Message  `json:"messages"`
	Temperature *float64   `json:"temperature,omitempty"`
	MaxTokens   *int       `json:"max_tokens,omitempty"`
	TopP        *float64   `json:"top_p,omitempty"`
	Stream      bool       `json:"stream,omitempty"`
	Stop        []string   `json:"stop,omitempty"`
	User        string     `json:"user,omitempty"`

	// Gateway-specific options
	GatewayOptions *GatewayOptions `json:"x-gateway,omitempty"`
}

// Message represents a chat message
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

// GatewayOptions holds gateway-specific request options
type GatewayOptions struct {
	Cache      bool     `json:"cache,omitempty"`
	Fallback   []string `json:"fallback,omitempty"`
	TimeoutMS  int      `json:"timeout_ms,omitempty"`
	RetryCount int      `json:"retry_count,omitempty"`
	BudgetID   string   `json:"budget_id,omitempty"`
}

// ChatCompletionResponse represents a unified chat completion response
type ChatCompletionResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`

	// Gateway metadata
	Provider     string  `json:"provider,omitempty"`
	CachedResult bool    `json:"cached_result,omitempty"`
	LatencyMS    float64 `json:"latency_ms,omitempty"`
	Cost         float64 `json:"cost,omitempty"`
}

// Choice represents a completion choice
type Choice struct {
	Index        int      `json:"index"`
	Message      Message  `json:"message"`
	FinishReason string   `json:"finish_reason"`
}

// Usage represents token usage statistics
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatCompletionStream represents a streaming response
type ChatCompletionStream interface {
	Recv() (*ChatCompletionChunk, error)
	Close() error
}

// ChatCompletionChunk represents a streaming chunk
type ChatCompletionChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
}

// ChunkChoice represents a choice in a streaming chunk
type ChunkChoice struct {
	Index        int          `json:"index"`
	Delta        MessageDelta `json:"delta"`
	FinishReason string       `json:"finish_reason,omitempty"`
}

// MessageDelta represents the delta content in a streaming chunk
type MessageDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// ProviderError represents a provider-specific error
type ProviderError struct {
	Provider   string
	StatusCode int
	Message    string
	Retryable  bool
	Err        error
}

func (e *ProviderError) Error() string {
	if e.Err != nil {
		return e.Provider + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Provider + ": " + e.Message
}

func (e *ProviderError) Unwrap() error {
	return e.Err
}

// IsRetryable checks if the error is retryable
func (e *ProviderError) IsRetryable() bool {
	return e.Retryable
}

// StreamWrapper wraps an io.ReadCloser to implement ChatCompletionStream
type StreamWrapper struct {
	reader   io.ReadCloser
	provider string
	parser   StreamParser
}

// StreamParser parses provider-specific stream format
type StreamParser interface {
	Parse(data []byte) (*ChatCompletionChunk, error)
}

// NewStreamWrapper creates a new stream wrapper
func NewStreamWrapper(reader io.ReadCloser, provider string, parser StreamParser) *StreamWrapper {
	return &StreamWrapper{
		reader:   reader,
		provider: provider,
		parser:   parser,
	}
}
