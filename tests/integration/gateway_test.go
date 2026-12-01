//go:build integration
// +build integration

package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ishay60/llm-gateway/internal/auth"
	"github.com/ishay60/llm-gateway/internal/config"
	"github.com/ishay60/llm-gateway/internal/server"
)

func TestHealthEndpoint(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/health", nil)
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "healthy", resp["status"])
}

func TestProvidersHealthEndpoint(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/health/providers", nil)
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "providers")
	assert.Contains(t, resp, "circuit_breakers")
}

func TestChatCompletionsWithoutAuth(t *testing.T) {
	srv := setupTestServer(t)

	body := map[string]interface{}{
		"model": "gpt-3.5-turbo",
		"messages": []map[string]string{
			{"role": "user", "content": "Hello"},
		},
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestChatCompletionsInvalidRequest(t *testing.T) {
	srv := setupTestServer(t)

	body := map[string]interface{}{
		"messages": []map[string]string{
			{"role": "user", "content": "Hello"},
		},
		// Missing required "model" field
	}
	jsonBody, _ := json.Marshal(body)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUnknownOrMissingKeyIs401(t *testing.T) {
	srv := setupTestServer(t)

	for _, authz := range []string{"", "Bearer not-a-configured-key", "test-api-key"} {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "/v1/models", nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		srv.GetRouter().ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, "Authorization: %q", authz)
	}
}

func TestGetLimitsWithRateLimitingDisabled(t *testing.T) {
	cfg := testConfig()
	cfg.RateLimit.Enabled = false
	srv := newTestServer(t, cfg)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/limits", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"enabled":false,"user_id":"test-client"}`, w.Body.String())
}

func TestListModels(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "list", resp["object"])
	assert.NotEmpty(t, resp["data"])
}

func TestGetUsage(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/usage", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetCosts(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/usage/costs", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "total_cost")
	assert.Contains(t, resp, "budget_limit")
}

func TestGetLimits(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/limits", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "requests_per_minute")
	assert.Contains(t, resp, "tokens_per_minute")
}

func TestCacheStats(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/cache/stats", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestListProviders(t *testing.T) {
	srv := setupTestServer(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/gateway/v1/providers", nil)
	req.Header.Set("Authorization", "Bearer test-api-key")
	srv.GetRouter().ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Contains(t, resp, "providers")
}

func setupTestServer(t *testing.T) *server.Server {
	return newTestServer(t, testConfig())
}

func newTestServer(t *testing.T, cfg *config.Config) *server.Server {
	srv, err := server.New(cfg, nil)
	require.NoError(t, err)
	return srv
}

func testConfig() *config.Config {
	return &config.Config{
		Server: config.ServerConfig{
			Port:            8080,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    120 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Providers: config.ProvidersConfig{
			OpenAI: config.ProviderConfig{
				Enabled: true,
				APIKey:  "test-key",
				BaseURL: "https://api.openai.com/v1",
				Timeout: 60 * time.Second,
			},
		},
		Routing: config.RoutingConfig{
			DefaultProvider: "openai",
			Models:          config.DefaultModelConfigs(),
			FallbackTriggers: config.FallbackTriggersConfig{
				StatusCodes:   []int{429, 500, 502, 503},
				Timeout:       true,
				ErrorContains: []string{"rate_limit"},
			},
		},
		RateLimit: config.RateLimitConfig{
			Enabled:           true,
			RequestsPerMinute: 60,
			TokensPerMinute:   100000,
			BurstSize:         10,
			CleanupInterval:   5 * time.Minute,
		},
		Cache: config.CacheConfig{
			Enabled: false, // Disable cache for tests
		},
		Metrics: config.MetricsConfig{
			Enabled: true,
			Path:    "/metrics",
		},
		Budget: config.BudgetConfig{
			Enabled:      true,
			DefaultLimit: 100.0,
			AlertAt:      0.8,
		},
		Clients: []auth.KeyEntry{
			{KeySHA256: auth.HashKey("test-api-key"), Client: auth.Client{ID: "test-client"}},
		},
	}
}
