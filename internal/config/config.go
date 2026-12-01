package config

import (
	"os"
	"time"

	"github.com/spf13/viper"

	"github.com/ishay60/llm-gateway/internal/auth"
)

// Config holds all configuration for the gateway
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	Providers ProvidersConfig `mapstructure:"providers"`
	Routing   RoutingConfig   `mapstructure:"routing"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
	Cache     CacheConfig     `mapstructure:"cache"`
	Metrics   MetricsConfig   `mapstructure:"metrics"`
	Logging   LoggingConfig   `mapstructure:"logging"`
	Budget    BudgetConfig    `mapstructure:"budget"`

	// Clients are the callers allowed to use the gateway, each with a hashed key.
	Clients []auth.KeyEntry `mapstructure:"clients"`
}

// ServerConfig holds server-related configuration
type ServerConfig struct {
	Port            int           `mapstructure:"port"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

// ProvidersConfig holds all provider configurations
type ProvidersConfig struct {
	OpenAI    ProviderConfig `mapstructure:"openai"`
	Anthropic ProviderConfig `mapstructure:"anthropic"`
	Cohere    ProviderConfig `mapstructure:"cohere"`
}

// ProviderConfig holds configuration for a single provider
type ProviderConfig struct {
	Enabled    bool          `mapstructure:"enabled"`
	APIKey     string        `mapstructure:"api_key"`
	BaseURL    string        `mapstructure:"base_url"`
	Timeout    time.Duration `mapstructure:"timeout"`
	MaxRetries int           `mapstructure:"max_retries"`
}

// RoutingConfig holds routing configuration
type RoutingConfig struct {
	DefaultProvider  string                 `mapstructure:"default_provider"`
	Models           map[string]ModelConfig `mapstructure:"models"`
	FallbackTriggers FallbackTriggersConfig `mapstructure:"fallback_triggers"`
}

// ModelConfig holds configuration for a specific model
type ModelConfig struct {
	Provider        string   `mapstructure:"provider"`
	Fallback        []string `mapstructure:"fallback"`
	MaxTokens       int      `mapstructure:"max_tokens"`
	CostPer1kInput  float64  `mapstructure:"cost_per_1k_input"`
	CostPer1kOutput float64  `mapstructure:"cost_per_1k_output"`
}

// FallbackTriggersConfig defines when to trigger fallback
type FallbackTriggersConfig struct {
	StatusCodes   []int    `mapstructure:"status_codes"`
	Timeout       bool     `mapstructure:"timeout"`
	ErrorContains []string `mapstructure:"error_contains"`
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	Enabled           bool          `mapstructure:"enabled"`
	RequestsPerMinute int           `mapstructure:"requests_per_minute"`
	TokensPerMinute   int           `mapstructure:"tokens_per_minute"`
	BurstSize         int           `mapstructure:"burst_size"`
	CleanupInterval   time.Duration `mapstructure:"cleanup_interval"`
}

// CacheConfig holds caching configuration
type CacheConfig struct {
	Enabled bool          `mapstructure:"enabled"`
	TTL     time.Duration `mapstructure:"ttl"`
	Redis   RedisConfig   `mapstructure:"redis"`
}

// RedisConfig holds Redis configuration
type RedisConfig struct {
	Address  string `mapstructure:"address"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// MetricsConfig holds metrics configuration
type MetricsConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Path    string `mapstructure:"path"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level      string `mapstructure:"level"`
	Format     string `mapstructure:"format"`
	OutputPath string `mapstructure:"output_path"`
}

// BudgetConfig holds budget and cost tracking configuration
type BudgetConfig struct {
	Enabled      bool               `mapstructure:"enabled"`
	DefaultLimit float64            `mapstructure:"default_limit"`
	AlertAt      float64            `mapstructure:"alert_at"` // Percentage, e.g., 0.8 for 80%
	Limits       map[string]float64 `mapstructure:"limits"`   // User/org specific limits
}

// Load loads configuration from file and environment
func Load(configPath string) (*Config, error) {
	v := viper.New()

	// Set defaults
	setDefaults(v)

	// Read config file if provided
	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			// Config file is optional
			if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
				return nil, err
			}
		}
	}

	// Override with environment variables
	v.AutomaticEnv()
	bindEnvVars(v)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	// Load API keys from environment if not set in config
	loadAPIKeysFromEnv(&cfg)

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	// Server defaults
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.read_timeout", 30*time.Second)
	v.SetDefault("server.write_timeout", 120*time.Second)
	v.SetDefault("server.shutdown_timeout", 10*time.Second)

	// Provider defaults
	v.SetDefault("providers.openai.enabled", true)
	v.SetDefault("providers.openai.base_url", "https://api.openai.com/v1")
	v.SetDefault("providers.openai.timeout", 60*time.Second)
	v.SetDefault("providers.openai.max_retries", 3)

	v.SetDefault("providers.anthropic.enabled", true)
	v.SetDefault("providers.anthropic.base_url", "https://api.anthropic.com/v1")
	v.SetDefault("providers.anthropic.timeout", 60*time.Second)
	v.SetDefault("providers.anthropic.max_retries", 3)

	v.SetDefault("providers.cohere.enabled", true)
	v.SetDefault("providers.cohere.base_url", "https://api.cohere.ai/v1")
	v.SetDefault("providers.cohere.timeout", 60*time.Second)
	v.SetDefault("providers.cohere.max_retries", 3)

	// Routing defaults
	v.SetDefault("routing.default_provider", "openai")
	v.SetDefault("routing.fallback_triggers.status_codes", []int{429, 500, 502, 503})
	v.SetDefault("routing.fallback_triggers.timeout", true)
	v.SetDefault("routing.fallback_triggers.error_contains", []string{"rate_limit", "overloaded"})

	// Rate limit defaults
	v.SetDefault("rate_limit.enabled", true)
	v.SetDefault("rate_limit.requests_per_minute", 60)
	v.SetDefault("rate_limit.tokens_per_minute", 100000)
	v.SetDefault("rate_limit.burst_size", 10)
	v.SetDefault("rate_limit.cleanup_interval", 5*time.Minute)

	// Cache defaults
	v.SetDefault("cache.enabled", true)
	v.SetDefault("cache.ttl", 1*time.Hour)
	v.SetDefault("cache.redis.address", "localhost:6379")
	v.SetDefault("cache.redis.db", 0)

	// Metrics defaults
	v.SetDefault("metrics.enabled", true)
	v.SetDefault("metrics.path", "/metrics")

	// Logging defaults
	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.format", "json")
	v.SetDefault("logging.output_path", "stdout")

	// Budget defaults
	v.SetDefault("budget.enabled", true)
	v.SetDefault("budget.default_limit", 100.0) // $100 default
	v.SetDefault("budget.alert_at", 0.8)
}

func bindEnvVars(v *viper.Viper) {
	_ = v.BindEnv("server.port", "GATEWAY_PORT")
	_ = v.BindEnv("providers.openai.api_key", "OPENAI_API_KEY")
	_ = v.BindEnv("providers.anthropic.api_key", "ANTHROPIC_API_KEY")
	_ = v.BindEnv("providers.cohere.api_key", "COHERE_API_KEY")
	_ = v.BindEnv("cache.redis.address", "REDIS_ADDRESS")
	_ = v.BindEnv("cache.redis.password", "REDIS_PASSWORD")
}

func loadAPIKeysFromEnv(cfg *Config) {
	if cfg.Providers.OpenAI.APIKey == "" {
		cfg.Providers.OpenAI.APIKey = os.Getenv("OPENAI_API_KEY")
	}
	if cfg.Providers.Anthropic.APIKey == "" {
		cfg.Providers.Anthropic.APIKey = os.Getenv("ANTHROPIC_API_KEY")
	}
	if cfg.Providers.Cohere.APIKey == "" {
		cfg.Providers.Cohere.APIKey = os.Getenv("COHERE_API_KEY")
	}
}

// DefaultModelConfigs returns default model configurations
func DefaultModelConfigs() map[string]ModelConfig {
	return map[string]ModelConfig{
		"gpt-4": {
			Provider:        "openai",
			Fallback:        []string{"anthropic/claude-3-opus"},
			MaxTokens:       8192,
			CostPer1kInput:  0.03,
			CostPer1kOutput: 0.06,
		},
		"gpt-4-turbo": {
			Provider:        "openai",
			Fallback:        []string{"anthropic/claude-3-opus"},
			MaxTokens:       128000,
			CostPer1kInput:  0.01,
			CostPer1kOutput: 0.03,
		},
		"gpt-3.5-turbo": {
			Provider:        "openai",
			Fallback:        []string{"anthropic/claude-3-haiku", "cohere/command"},
			MaxTokens:       16385,
			CostPer1kInput:  0.0005,
			CostPer1kOutput: 0.0015,
		},
		"claude-3-opus": {
			Provider:        "anthropic",
			Fallback:        []string{"gpt-4"},
			MaxTokens:       200000,
			CostPer1kInput:  0.015,
			CostPer1kOutput: 0.075,
		},
		"claude-3-sonnet": {
			Provider:        "anthropic",
			Fallback:        []string{"gpt-4-turbo"},
			MaxTokens:       200000,
			CostPer1kInput:  0.003,
			CostPer1kOutput: 0.015,
		},
		"claude-3-haiku": {
			Provider:        "anthropic",
			Fallback:        []string{"gpt-3.5-turbo"},
			MaxTokens:       200000,
			CostPer1kInput:  0.00025,
			CostPer1kOutput: 0.00125,
		},
		"command": {
			Provider:        "cohere",
			Fallback:        []string{"gpt-3.5-turbo"},
			MaxTokens:       4096,
			CostPer1kInput:  0.0005,
			CostPer1kOutput: 0.0015,
		},
		"command-r": {
			Provider:        "cohere",
			Fallback:        []string{"gpt-4-turbo"},
			MaxTokens:       128000,
			CostPer1kInput:  0.0005,
			CostPer1kOutput: 0.0015,
		},
	}
}
