package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/ishay60/llm-gateway/internal/providers"
)

var (
	// ErrCacheMiss indicates the item was not found in cache
	ErrCacheMiss = errors.New("cache miss")
)

// Cache provides caching functionality for LLM responses
type Cache interface {
	// Get retrieves a cached response
	Get(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error)
	// Set stores a response in cache
	Set(ctx context.Context, req *providers.ChatCompletionRequest, resp *providers.ChatCompletionResponse) error
	// Delete removes an entry from cache
	Delete(ctx context.Context, req *providers.ChatCompletionRequest) error
	// Clear clears all cache entries
	Clear(ctx context.Context) error
	// Stats returns cache statistics
	Stats(ctx context.Context) (*Stats, error)
}

// Stats holds cache statistics
type Stats struct {
	Hits       int64   `json:"hits"`
	Misses     int64   `json:"misses"`
	HitRate    float64 `json:"hit_rate"`
	TotalKeys  int64   `json:"total_keys"`
	MemoryUsed int64   `json:"memory_used_bytes"`
}

// Config holds cache configuration
type Config struct {
	TTL           time.Duration
	RedisAddress  string
	RedisPassword string
	RedisDB       int
}

// RedisCache implements Cache using Redis
type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
	hits   int64
	misses int64
}

// NewRedisCache creates a new Redis-based cache
func NewRedisCache(cfg Config) (*RedisCache, error) {
	if cfg.TTL == 0 {
		cfg.TTL = 1 * time.Hour
	}

	client := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddress,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	return &RedisCache{
		client: client,
		ttl:    cfg.TTL,
	}, nil
}

// Get retrieves a cached response
func (c *RedisCache) Get(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error) {
	key := c.generateKey(req)

	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			c.misses++
			return nil, ErrCacheMiss
		}
		return nil, err
	}

	var resp providers.ChatCompletionResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}

	c.hits++
	resp.CachedResult = true
	return &resp, nil
}

// Set stores a response in cache
func (c *RedisCache) Set(ctx context.Context, req *providers.ChatCompletionRequest, resp *providers.ChatCompletionResponse) error {
	key := c.generateKey(req)

	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, key, data, c.ttl).Err()
}

// Delete removes an entry from cache
func (c *RedisCache) Delete(ctx context.Context, req *providers.ChatCompletionRequest) error {
	key := c.generateKey(req)
	return c.client.Del(ctx, key).Err()
}

// Clear clears all cache entries
func (c *RedisCache) Clear(ctx context.Context) error {
	iter := c.client.Scan(ctx, 0, "llm-gateway:cache:*", 100).Iterator()
	for iter.Next(ctx) {
		c.client.Del(ctx, iter.Val())
	}
	return iter.Err()
}

// Stats returns cache statistics
func (c *RedisCache) Stats(ctx context.Context) (*Stats, error) {
	// Get number of keys
	keys, err := c.client.Keys(ctx, "llm-gateway:cache:*").Result()
	if err != nil {
		return nil, err
	}

	total := c.hits + c.misses
	hitRate := float64(0)
	if total > 0 {
		hitRate = float64(c.hits) / float64(total)
	}

	// Get memory info
	info, _ := c.client.Info(ctx, "memory").Result()
	_ = info // Could parse this for memory_used_bytes

	return &Stats{
		Hits:      c.hits,
		Misses:    c.misses,
		HitRate:   hitRate,
		TotalKeys: int64(len(keys)),
	}, nil
}

// Close closes the Redis connection
func (c *RedisCache) Close() error {
	return c.client.Close()
}

func (c *RedisCache) generateKey(req *providers.ChatCompletionRequest) string {
	// Create a deterministic key from the request
	keyData := struct {
		Model       string              `json:"model"`
		Messages    []providers.Message `json:"messages"`
		Temperature *float64            `json:"temperature,omitempty"`
		MaxTokens   *int                `json:"max_tokens,omitempty"`
		TopP        *float64            `json:"top_p,omitempty"`
	}{
		Model:       req.Model,
		Messages:    req.Messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		TopP:        req.TopP,
	}

	data, _ := json.Marshal(keyData)
	hash := sha256.Sum256(data)
	return "llm-gateway:cache:" + hex.EncodeToString(hash[:])
}

// MemoryCache implements Cache using in-memory storage (for testing)
type MemoryCache struct {
	data   map[string]cacheEntry
	ttl    time.Duration
	hits   int64
	misses int64
}

type cacheEntry struct {
	response  *providers.ChatCompletionResponse
	expiresAt time.Time
}

// NewMemoryCache creates a new in-memory cache
func NewMemoryCache(ttl time.Duration) *MemoryCache {
	if ttl == 0 {
		ttl = 1 * time.Hour
	}
	return &MemoryCache{
		data: make(map[string]cacheEntry),
		ttl:  ttl,
	}
}

// Get retrieves a cached response
func (c *MemoryCache) Get(ctx context.Context, req *providers.ChatCompletionRequest) (*providers.ChatCompletionResponse, error) {
	key := c.generateKey(req)

	entry, ok := c.data[key]
	if !ok || time.Now().After(entry.expiresAt) {
		c.misses++
		return nil, ErrCacheMiss
	}

	c.hits++
	resp := *entry.response
	resp.CachedResult = true
	return &resp, nil
}

// Set stores a response in cache
func (c *MemoryCache) Set(ctx context.Context, req *providers.ChatCompletionRequest, resp *providers.ChatCompletionResponse) error {
	key := c.generateKey(req)
	c.data[key] = cacheEntry{
		response:  resp,
		expiresAt: time.Now().Add(c.ttl),
	}
	return nil
}

// Delete removes an entry from cache
func (c *MemoryCache) Delete(ctx context.Context, req *providers.ChatCompletionRequest) error {
	key := c.generateKey(req)
	delete(c.data, key)
	return nil
}

// Clear clears all cache entries
func (c *MemoryCache) Clear(ctx context.Context) error {
	c.data = make(map[string]cacheEntry)
	return nil
}

// Stats returns cache statistics
func (c *MemoryCache) Stats(ctx context.Context) (*Stats, error) {
	total := c.hits + c.misses
	hitRate := float64(0)
	if total > 0 {
		hitRate = float64(c.hits) / float64(total)
	}

	return &Stats{
		Hits:      c.hits,
		Misses:    c.misses,
		HitRate:   hitRate,
		TotalKeys: int64(len(c.data)),
	}, nil
}

func (c *MemoryCache) generateKey(req *providers.ChatCompletionRequest) string {
	keyData := struct {
		Model       string              `json:"model"`
		Messages    []providers.Message `json:"messages"`
		Temperature *float64            `json:"temperature,omitempty"`
		MaxTokens   *int                `json:"max_tokens,omitempty"`
		TopP        *float64            `json:"top_p,omitempty"`
	}{
		Model:       req.Model,
		Messages:    req.Messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		TopP:        req.TopP,
	}

	data, _ := json.Marshal(keyData)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}
