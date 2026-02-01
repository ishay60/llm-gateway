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

	"github.com/google/uuid"
)

// CohereProvider implements the Provider interface for Cohere
type CohereProvider struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// CohereConfig holds Cohere provider configuration
type CohereConfig struct {
	APIKey  string
	BaseURL string
	Timeout time.Duration
}

// NewCohereProvider creates a new Cohere provider
func NewCohereProvider(cfg CohereConfig) *CohereProvider {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.cohere.ai/v1"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}

	return &CohereProvider{
		apiKey:  cfg.APIKey,
		baseURL: strings.TrimSuffix(cfg.BaseURL, "/"),
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// Name returns the provider name
func (p *CohereProvider) Name() string {
	return "cohere"
}

// SupportsModel checks if the provider supports a given model
func (p *CohereProvider) SupportsModel(model string) bool {
	supportedModels := map[string]bool{
		"command":          true,
		"command-r":        true,
		"command-r-plus":   true,
		"command-light":    true,
		"command-nightly":  true,
	}
	return supportedModels[model]
}

// Health checks provider health
func (p *CohereProvider) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("health check failed: status %d", resp.StatusCode)
	}
	return nil
}

// cohereRequest represents the Cohere chat API request format
type cohereRequest struct {
	Model             string           `json:"model"`
	Message           string           `json:"message"`
	ChatHistory       []cohereMessage  `json:"chat_history,omitempty"`
	Preamble          string           `json:"preamble,omitempty"`
	Temperature       *float64         `json:"temperature,omitempty"`
	MaxTokens         *int             `json:"max_tokens,omitempty"`
	P                 *float64         `json:"p,omitempty"`
	Stream            bool             `json:"stream,omitempty"`
	StopSequences     []string         `json:"stop_sequences,omitempty"`
}

type cohereMessage struct {
	Role    string `json:"role"`
	Message string `json:"message"`
}

// cohereResponse represents the Cohere chat API response format
type cohereResponse struct {
	ResponseID    string            `json:"response_id"`
	Text          string            `json:"text"`
	GenerationID  string            `json:"generation_id"`
	ChatHistory   []cohereMessage   `json:"chat_history"`
	FinishReason  string            `json:"finish_reason"`
	Meta          cohereMeta        `json:"meta"`
}

type cohereMeta struct {
	APIVersion struct {
		Version string `json:"version"`
	} `json:"api_version"`
	BilledUnits struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"billed_units"`
	Tokens struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"tokens"`
}

// ChatCompletion sends a chat completion request
func (p *CohereProvider) ChatCompletion(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	// Convert to Cohere format
	cohereReq := p.convertRequest(req)

	// Make HTTP request
	body, err := json.Marshal(cohereReq)
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to marshal request",
			Err:      err,
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat", bytes.NewReader(body))
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to create request",
			Err:      err,
		}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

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

	var cohereResp cohereResponse
	if err := json.Unmarshal(respBody, &cohereResp); err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to unmarshal response",
			Err:      err,
		}
	}

	return p.convertResponse(&cohereResp, req.Model), nil
}

// ChatCompletionStream sends a streaming chat completion request
func (p *CohereProvider) ChatCompletionStream(ctx context.Context, req *ChatCompletionRequest) (ChatCompletionStream, error) {
	// Convert to Cohere format
	cohereReq := p.convertRequest(req)
	cohereReq.Stream = true

	// Make HTTP request
	body, err := json.Marshal(cohereReq)
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to marshal request",
			Err:      err,
		}
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat", bytes.NewReader(body))
	if err != nil {
		return nil, &ProviderError{
			Provider: p.Name(),
			Message:  "failed to create request",
			Err:      err,
		}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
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

	return &cohereStream{
		reader: bufio.NewReader(resp.Body),
		closer: resp.Body,
		model:  req.Model,
	}, nil
}

func (p *CohereProvider) convertRequest(req *ChatCompletionRequest) *cohereRequest {
	var preamble string
	var chatHistory []cohereMessage
	var lastUserMessage string

	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			preamble = m.Content
		case "user":
			// Keep the last user message separate
			if lastUserMessage != "" {
				chatHistory = append(chatHistory, cohereMessage{
					Role:    "USER",
					Message: lastUserMessage,
				})
			}
			lastUserMessage = m.Content
		case "assistant":
			chatHistory = append(chatHistory, cohereMessage{
				Role:    "CHATBOT",
				Message: m.Content,
			})
		}
	}

	// Map model names
	model := p.mapModelName(req.Model)

	return &cohereRequest{
		Model:         model,
		Message:       lastUserMessage,
		ChatHistory:   chatHistory,
		Preamble:      preamble,
		Temperature:   req.Temperature,
		MaxTokens:     req.MaxTokens,
		P:             req.TopP,
		Stream:        req.Stream,
		StopSequences: req.Stop,
	}
}

func (p *CohereProvider) mapModelName(model string) string {
	// Map common model names to Cohere format
	modelMap := map[string]string{
		"command":        "command",
		"command-r":      "command-r",
		"command-r-plus": "command-r-plus",
	}

	if mapped, ok := modelMap[model]; ok {
		return mapped
	}
	return model
}

func (p *CohereProvider) convertResponse(resp *cohereResponse, model string) *ChatCompletionResponse {
	// Map finish_reason to OpenAI format
	finishReason := "stop"
	switch resp.FinishReason {
	case "MAX_TOKENS":
		finishReason = "length"
	case "COMPLETE":
		finishReason = "stop"
	}

	inputTokens := resp.Meta.Tokens.InputTokens
	outputTokens := resp.Meta.Tokens.OutputTokens
	if inputTokens == 0 {
		inputTokens = resp.Meta.BilledUnits.InputTokens
	}
	if outputTokens == 0 {
		outputTokens = resp.Meta.BilledUnits.OutputTokens
	}

	return &ChatCompletionResponse{
		ID:      resp.ResponseID,
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
		Choices: []Choice{
			{
				Index: 0,
				Message: Message{
					Role:    "assistant",
					Content: resp.Text,
				},
				FinishReason: finishReason,
			},
		},
		Usage: Usage{
			PromptTokens:     inputTokens,
			CompletionTokens: outputTokens,
			TotalTokens:      inputTokens + outputTokens,
		},
		Provider: p.Name(),
	}
}

func (p *CohereProvider) handleError(statusCode int, body []byte) *ProviderError {
	var errResp struct {
		Message string `json:"message"`
	}
	json.Unmarshal(body, &errResp)

	message := "unknown error"
	if errResp.Message != "" {
		message = errResp.Message
	}

	retryable := statusCode == 429 || statusCode >= 500

	return &ProviderError{
		Provider:   p.Name(),
		StatusCode: statusCode,
		Message:    message,
		Retryable:  retryable,
	}
}

// cohereStream implements ChatCompletionStream for Cohere
type cohereStream struct {
	reader *bufio.Reader
	closer io.Closer
	model  string
	msgID  string
}

func (s *cohereStream) Recv() (*ChatCompletionChunk, error) {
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

		var event map[string]interface{}
		if err := json.Unmarshal(line, &event); err != nil {
			continue
		}

		eventType, _ := event["event_type"].(string)

		switch eventType {
		case "stream-start":
			if id, ok := event["generation_id"].(string); ok {
				s.msgID = id
			} else {
				s.msgID = uuid.New().String()
			}
			continue

		case "text-generation":
			text, _ := event["text"].(string)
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

		case "stream-end":
			finishReason := "stop"
			if reason, ok := event["finish_reason"].(string); ok && reason == "MAX_TOKENS" {
				finishReason = "length"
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

func (s *cohereStream) Close() error {
	return s.closer.Close()
}
