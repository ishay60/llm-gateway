package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIProviderName(t *testing.T) {
	provider := NewOpenAIProvider(OpenAIConfig{
		APIKey: "test-key",
	})

	assert.Equal(t, "openai", provider.Name())
}

func TestOpenAISupportsModel(t *testing.T) {
	provider := NewOpenAIProvider(OpenAIConfig{
		APIKey: "test-key",
	})

	// Should support these models
	assert.True(t, provider.SupportsModel("gpt-4"))
	assert.True(t, provider.SupportsModel("gpt-4-turbo"))
	assert.True(t, provider.SupportsModel("gpt-3.5-turbo"))

	// Should not support these
	assert.False(t, provider.SupportsModel("claude-3-opus"))
	assert.False(t, provider.SupportsModel("command"))
}

func TestOpenAIChatCompletion(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Contains(t, r.Header.Get("Authorization"), "Bearer")

		resp := map[string]interface{}{
			"id":      "chatcmpl-123",
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   "gpt-3.5-turbo",
			"choices": []map[string]interface{}{
				{
					"index": 0,
					"message": map[string]interface{}{
						"role":    "assistant",
						"content": "Hello! How can I help you?",
					},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]interface{}{
				"prompt_tokens":     10,
				"completion_tokens": 20,
				"total_tokens":      30,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	provider := NewOpenAIProvider(OpenAIConfig{
		APIKey:  "test-key",
		BaseURL: server.URL,
		Timeout: 30 * time.Second,
	})

	req := &ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []Message{
			{Role: "user", Content: "Hello"},
		},
	}

	resp, err := provider.ChatCompletion(context.Background(), req)
	require.NoError(t, err)

	assert.Equal(t, "chatcmpl-123", resp.ID)
	assert.Equal(t, "openai", resp.Provider)
	assert.Len(t, resp.Choices, 1)
	assert.Equal(t, "Hello! How can I help you?", resp.Choices[0].Message.Content)
	assert.Equal(t, 10, resp.Usage.PromptTokens)
	assert.Equal(t, 20, resp.Usage.CompletionTokens)
}

func TestOpenAIChatCompletionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error": map[string]interface{}{
				"message": "Rate limit exceeded",
				"type":    "rate_limit_error",
			},
		})
	}))
	defer server.Close()

	provider := NewOpenAIProvider(OpenAIConfig{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	req := &ChatCompletionRequest{
		Model: "gpt-3.5-turbo",
		Messages: []Message{
			{Role: "user", Content: "Hello"},
		},
	}

	_, err := provider.ChatCompletion(context.Background(), req)
	require.Error(t, err)

	var providerErr *ProviderError
	require.ErrorAs(t, err, &providerErr)
	assert.Equal(t, 429, providerErr.StatusCode)
	assert.True(t, providerErr.IsRetryable())
}

func TestOpenAIConvertRequest(t *testing.T) {
	provider := NewOpenAIProvider(OpenAIConfig{
		APIKey: "test-key",
	})

	temp := 0.7
	maxTokens := 1000
	topP := 0.9

	req := &ChatCompletionRequest{
		Model: "gpt-4",
		Messages: []Message{
			{Role: "system", Content: "You are helpful"},
			{Role: "user", Content: "Hello"},
		},
		Temperature: &temp,
		MaxTokens:   &maxTokens,
		TopP:        &topP,
		Stop:        []string{"\n"},
	}

	openAIReq := provider.convertRequest(req)

	assert.Equal(t, "gpt-4", openAIReq.Model)
	assert.Len(t, openAIReq.Messages, 2)
	assert.Equal(t, 0.7, *openAIReq.Temperature)
	assert.Equal(t, 1000, *openAIReq.MaxTokens)
	assert.Equal(t, 0.9, *openAIReq.TopP)
	assert.Equal(t, []string{"\n"}, openAIReq.Stop)
}
