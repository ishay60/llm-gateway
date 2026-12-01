package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("")
	require.NoError(t, err)

	// Server defaults
	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, 30*time.Second, cfg.Server.ReadTimeout)
	assert.Equal(t, 120*time.Second, cfg.Server.WriteTimeout)

	// Provider defaults
	assert.True(t, cfg.Providers.OpenAI.Enabled)
	assert.Equal(t, "https://api.openai.com/v1", cfg.Providers.OpenAI.BaseURL)

	// Rate limit defaults
	assert.True(t, cfg.RateLimit.Enabled)
	assert.Equal(t, 60, cfg.RateLimit.RequestsPerMinute)
	assert.Equal(t, 100000, cfg.RateLimit.TokensPerMinute)

	// Cache defaults
	assert.True(t, cfg.Cache.Enabled)
	assert.Equal(t, "localhost:6379", cfg.Cache.Redis.Address)

	// Metrics defaults
	assert.True(t, cfg.Metrics.Enabled)
	assert.Equal(t, "/metrics", cfg.Metrics.Path)
}

func TestLoadFromEnvironment(t *testing.T) {
	// Set environment variables
	os.Setenv("OPENAI_API_KEY", "test-openai-key")
	os.Setenv("ANTHROPIC_API_KEY", "test-anthropic-key")
	os.Setenv("COHERE_API_KEY", "test-cohere-key")
	defer func() {
		os.Unsetenv("OPENAI_API_KEY")
		os.Unsetenv("ANTHROPIC_API_KEY")
		os.Unsetenv("COHERE_API_KEY")
	}()

	cfg, err := Load("")
	require.NoError(t, err)

	assert.Equal(t, "test-openai-key", cfg.Providers.OpenAI.APIKey)
	assert.Equal(t, "test-anthropic-key", cfg.Providers.Anthropic.APIKey)
	assert.Equal(t, "test-cohere-key", cfg.Providers.Cohere.APIKey)
}

func TestDefaultModelConfigs(t *testing.T) {
	configs := DefaultModelConfigs()

	// Check GPT-4
	gpt4, ok := configs["gpt-4"]
	assert.True(t, ok)
	assert.Equal(t, "openai", gpt4.Provider)
	assert.NotEmpty(t, gpt4.Fallback)
	assert.Equal(t, 8192, gpt4.MaxTokens)
	assert.Greater(t, gpt4.CostPer1kInput, 0.0)
	assert.Greater(t, gpt4.CostPer1kOutput, 0.0)

	// Check Claude-3
	claude, ok := configs["claude-3-opus"]
	assert.True(t, ok)
	assert.Equal(t, "anthropic", claude.Provider)
	assert.NotEmpty(t, claude.Fallback)

	// Check Cohere
	command, ok := configs["command"]
	assert.True(t, ok)
	assert.Equal(t, "cohere", command.Provider)
}

func TestFallbackTriggersDefault(t *testing.T) {
	cfg, err := Load("")
	require.NoError(t, err)

	triggers := cfg.Routing.FallbackTriggers
	assert.Contains(t, triggers.StatusCodes, 429)
	assert.Contains(t, triggers.StatusCodes, 500)
	assert.Contains(t, triggers.StatusCodes, 502)
	assert.Contains(t, triggers.StatusCodes, 503)
	assert.True(t, triggers.Timeout)
	assert.Contains(t, triggers.ErrorContains, "rate_limit")
}

func TestLoadClients(t *testing.T) {
	cfg, err := Load("../../tests/load/config.loadtest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Clients) != 1 {
		t.Fatalf("clients = %+v, want 1 entry", cfg.Clients)
	}
	c := cfg.Clients[0]
	if c.Client.ID != "loadtest" || len(c.KeySHA256) != 64 {
		t.Fatalf("client = %+v, want id loadtest with a 64-char key_sha256", c)
	}
}
