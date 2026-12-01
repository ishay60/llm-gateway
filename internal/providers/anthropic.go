package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AnthropicProvider implements the Provider interface for Anthropic
type AnthropicProvider struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// AnthropicConfig holds Anthropic provider configuration
type AnthropicConfig struct {
	APIKey  string
	BaseURL string
	Timeout time.Duration
}

// NewAnthropicProvider creates a new Anthropic provider
func NewAnthropicProvider(cfg AnthropicConfig) *AnthropicProvider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.anthropic.com/v1"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}

	return &AnthropicProvider{
		apiKey:  cfg.APIKey,
		baseURL: strings.TrimSuffix(cfg.BaseURL, "/"),
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// Name returns the provider name
func (p *AnthropicProvider) Name() string {
	return "anthropic"
}

// SupportsModel checks if the provider supports a given model
func (p *AnthropicProvider) SupportsModel(model string) bool {
	supportedModels := map[string]bool{
		"claude-3-opus":              true,
		"claude-3-opus-20240229":     true,
		"claude-3-sonnet":            true,
		"claude-3-sonnet-20240229":   true,
		"claude-3-haiku":             true,
		"claude-3-haiku-20240307":    true,
		"claude-3-5-sonnet":          true,
		"claude-3-5-sonnet-20240620": true,
		"claude-3-5-sonnet-20241022": true,
	}
	return supportedModels[model]
}

// Health checks provider health
func (p *AnthropicProvider) Health(ctx context.Context) error {
	// Anthropic doesn't have a simple health endpoint, so we make a minimal request
	req, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", strings.NewReader(`{
		"model": "claude-3-haiku-20240307",
		"max_tokens": 1,
		"messages": [{"role": "user", "content": "hi"}]
	}`))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 401 means invalid key, but connection works
	// 200 means everything works
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusOK {
		return nil
	}
	return fmt.Errorf("health check failed: status %d", resp.StatusCode)
}

// anthropicRequest represents the Anthropic API request format
type anthropicRequest struct {
	Model         string             `json:"model"`
	Messages      []anthropicMessage `json:"messages"`
	MaxTokens     int                `json:"max_tokens"`
	Temperature   *float64           `json:"temperature,omitempty"`
	TopP          *float64           `json:"top_p,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	System        string             `json:"system,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// anthropicResponse represents the Anthropic API response format
type anthropicResponse struct {
	ID           string             `json:"id"`
	Type         string             `json:"type"`
	Role         string             `json:"role"`
	Content      []anthropicContent `json:"content"`
	Model        string             `json:"model"`
	StopReason   string             `json:"stop_reason"`
	StopSequence string             `json:"stop_sequence,omitempty"`
	Usage        anthropicUsage     `json:"usage"`
	Error        *anthropicError    `json:"error,omitempty"`
}

type anthropicContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type anthropicError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ChatCompletion sends a chat completion request
func (p *AnthropicProvider) ChatCompletion(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	// Convert to Anthropic format
	anthropicReq := p.convertRequest(req)

	// Make HTTP request
	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to marshal request",
			Err:      err,
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to create request",
			Err:      err,
		}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, &ProviderError{
			Provider:  p.Name(),
			Message:   "request failed",
			Retryable: true,
			Err:       err,
		}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to read response",
			Err:      err,
		}
	}

	if resp.StatusCode != http.StatusOK {
		return nil, p.handleError(resp.StatusCode, respBody)
	}

	var anthropicResp anthropicResponse
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to unmarshal response",
			Err:      err,
		}
	}

	return p.convertResponse(&anthropicResp), nil
}

// ChatCompletionStream sends a streaming chat completion request
func (p *AnthropicProvider) ChatCompletionStream(ctx context.Context, req *ChatCompletionRequest) (ChatCompletionStream, error) {
	// Convert to Anthropic format
	anthropicReq := p.convertRequest(req)
	anthropicReq.Stream = true

	// Make HTTP request
	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to marshal request",
			Err:      err,
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to create request",
			Err:      err,
		}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, &ProviderError{
			Provider:  p.Name(),
			Message:   "request failed",
			Retryable: true,
			Err:       err,
		}
	}

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, p.handleError(resp.StatusCode, respBody)
	}

	return &anthropicStream{
		reader: bufio.NewReader(resp.Body),
		closer: resp.Body,
	}, nil
}

func (p *AnthropicProvider) convertRequest(req *ChatCompletionRequest) *anthropicRequest {
	var system string
	var messages []anthropicMessage

	for _, m := range req.Messages {
		if m.Role == "system" {
			system = m.Content
		} else {
			// Anthropic uses "user" and "assistant" roles
			role := m.Role
			if role == "user" || role == "assistant" {
				messages = append(messages, anthropicMessage{
					Role:    role,
					Content: m.Content,
				})
			}
		}
	}

	maxTokens := 4096
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}

	// Map model names
	model := p.mapModelName(req.Model)

	return &anthropicRequest{
		Model:         model,
		Messages:      messages,
		MaxTokens:     maxTokens,
		Temperature:   req.Temperature,
		TopP:          req.TopP,
		Stream:        req.Stream,
		System:        system,
		StopSequences: req.Stop,
	}
}

func (p *AnthropicProvider) mapModelName(model string) string {
	// Map common model names to Anthropic format
	modelMap := map[string]string{
		"claude-3-opus":     "claude-3-opus-20240229",
		"claude-3-sonnet":   "claude-3-sonnet-20240229",
		"claude-3-haiku":    "claude-3-haiku-20240307",
		"claude-3-5-sonnet": "claude-3-5-sonnet-20241022",
	}

	if mapped, ok := modelMap[model]; ok {
		return mapped
	}
	return model
}

func (p *AnthropicProvider) convertResponse(resp *anthropicResponse) *ChatCompletionResponse {
	content := ""
	for _, c := range resp.Content {
		if c.Type == "text" {
			content += c.Text
		}
	}

	// Map stop_reason to OpenAI finish_reason
	finishReason := "stop"
	switch resp.StopReason {
	case "max_tokens":
		finishReason = "length"
	case "stop_sequence":
		finishReason = "stop"
	case "end_turn":
		finishReason = "stop"
	}

	return &ChatCompletionResponse{
		ID:      resp.ID,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   resp.Model,
		Choices: []Choice{
			{
				Index: 0,
				Message: Message{
					Role:    "assistant",
					Content: content,
				},
				FinishReason: finishReason,
			},
		},
		Usage: Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.InputTokens + resp.Usage.OutputTokens,
		},
		Provider: p.Name(),
	}
}

func (p *AnthropicProvider) handleError(statusCode int, body []byte) *ProviderError {
	var errResp struct {
		Error anthropicError `json:"error"`
	}
	_ = json.Unmarshal(body, &errResp) // best effort: errResp stays empty if the body is not JSON

	message := "unknown error"
	if errResp.Error.Message != "" {
		message = errResp.Error.Message
	}

	retryable := statusCode == 429 || statusCode >= 500

	return &ProviderError{
		Provider:   p.Name(),
		StatusCode: statusCode,
		Message:    message,
		Retryable:  retryable,
	}
}

// anthropicStream implements ChatCompletionStream for Anthropic
type anthropicStream struct {
	reader      *bufio.Reader
	closer      io.Closer
	msgID       string
	model       string
	inputTokens int
}

func (s *anthropicStream) Recv() (*ChatCompletionChunk, error) {
	for {
		line, err := s.reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return nil, io.EOF
			}
			return nil, err
		}

		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}

		// Parse event type
		if bytes.HasPrefix(line, []byte("event: ")) {
			eventType := string(bytes.TrimPrefix(line, []byte("event: ")))
			if eventType == "message_stop" {
				return nil, io.EOF
			}
			continue
		}

		// Skip non-data lines
		if !bytes.HasPrefix(line, []byte("data: ")) {
			continue
		}

		data := bytes.TrimPrefix(line, []byte("data: "))

		var event map[string]interface{}
		if err := json.Unmarshal(data, &event); err != nil {
			continue
		}

		eventType, _ := event["type"].(string)

		switch eventType {
		case "message_start":
			if msg, ok := event["message"].(map[string]interface{}); ok {
				s.msgID, _ = msg["id"].(string)
				s.model, _ = msg["model"].(string)
				if usage, ok := msg["usage"].(map[string]interface{}); ok {
					if input, ok := usage["input_tokens"].(float64); ok {
						s.inputTokens = int(input)
					}
				}
			}
			continue

		case "content_block_delta":
			if delta, ok := event["delta"].(map[string]interface{}); ok {
				if text, ok := delta["text"].(string); ok {
					return &ChatCompletionChunk{
						ID:      s.msgID,
						Object:  "chat.completion.chunk",
						Created: time.Now().Unix(),
						Model:   s.model,
						Choices: []ChunkChoice{
							{
								Index: 0,
								Delta: MessageDelta{
									Content: text,
								},
							},
						},
					}, nil
				}
			}

		case "message_delta":
			// Final message with stop reason
			finishReason := "stop"
			if delta, ok := event["delta"].(map[string]interface{}); ok {
				if sr, ok := delta["stop_reason"].(string); ok && sr == "max_tokens" {
					finishReason = "length"
				}
			}
			return &ChatCompletionChunk{
				ID:      s.msgID,
				Object:  "chat.completion.chunk",
				Created: time.Now().Unix(),
				Model:   s.model,
				Choices: []ChunkChoice{
					{
						Index:        0,
						Delta:        MessageDelta{},
						FinishReason: finishReason,
					},
				},
			}, nil
		}
	}
}

func (s *anthropicStream) Close() error {
	return s.closer.Close()
}
