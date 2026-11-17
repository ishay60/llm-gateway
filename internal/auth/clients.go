// Package auth identifies which client (service or team) is calling the gateway.
//
// SKELETON: signatures and intended behaviour only. See docs/real-traffic-plan.md, step 2.
//
// Today internal/server/server.go:authMiddleware accepts ANY bearer token and uses the raw
// token as the user ID. That raw token then becomes a rate-limit key, a budget key and a
// Prometheus label value (llm_gateway_cost_dollars{user=...}), which leaks the secret into
// metrics and lets a caller bypass limits by sending a new random token per request.
package auth

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
)

var (
	// ErrUnknownKey is returned when the presented key does not match any client.
	ErrUnknownKey = errors.New("unknown api key")
	// ErrNotImplemented marks skeleton code that still has to be written.
	ErrNotImplemented = errors.New("not implemented")
)

// ContextKey is the gin context key under which the authenticated *Client is stored.
const ContextKey = "gateway_client"

// Client is one caller of the gateway (for example "summary-engine").
//
// ID is stable and NOT secret: it is what goes into metric labels, Redis keys and logs.
// The API key itself is never stored in plain text and never logged.
type Client struct {
	ID   string
	Name string

	// Budget per budget period, in micro-USD (1 USD = 1_000_000). See decision D4 in the plan.
	BudgetMicroUSD int64

	RequestsPerMinute int64
	TokensPerMinute   int64

	// AllowedModels restricts which models (gateway names, e.g. "gpt-4o-mini") the client may call.
	// Empty means "all configured models".
	AllowedModels []string
}

// KeyEntry is how a client is declared in config: the key is stored as a SHA-256 hex digest.
type KeyEntry struct {
	KeySHA256 string `mapstructure:"key_sha256"`
	Client    Client `mapstructure:",squash"`
}

// KeyStore resolves a presented API key to a Client.
type KeyStore interface {
	// Lookup returns the client for rawKey or ErrUnknownKey.
	// Must be safe for concurrent use; it is called on every request.
	Lookup(ctx context.Context, rawKey string) (*Client, error)
}

// HashKey returns the hex-encoded SHA-256 of rawKey.
//
// TODO(ishay): implement with crypto/sha256 + encoding/hex.
// Interview point: why a fast hash (SHA-256) is acceptable for high-entropy random API keys
// while passwords need a slow KDF (bcrypt/argon2).
func HashKey(rawKey string) string {
	return ""
}

// StaticKeyStore is a KeyStore built from config at startup (decision D7: config now, Redis/DB later).
type StaticKeyStore struct {
	byHash map[string]*Client
}

// NewStaticKeyStore builds the lookup map.
//
// TODO(ishay):
//   - reject duplicate hashes and duplicate client IDs (return an error, do not start)
//   - reject empty IDs
//   - the map is read-only after construction, so no mutex is needed; say why in a comment
func NewStaticKeyStore(entries []KeyEntry) (*StaticKeyStore, error) {
	return nil, ErrNotImplemented
}

// Lookup implements KeyStore.
//
// TODO(ishay): hash rawKey, look it up in byHash, return ErrUnknownKey on miss.
// Optional: compare with crypto/subtle.ConstantTimeCompare and explain whether a map lookup
// on a hash already removes the timing side channel.
func (s *StaticKeyStore) Lookup(ctx context.Context, rawKey string) (*Client, error) {
	return nil, ErrNotImplemented
}

// Middleware replaces server.authMiddleware.
//
// Intended behaviour:
//   - read "Authorization: Bearer <key>"; missing or malformed -> 401, OpenAI-style error body
//   - store.Lookup; ErrUnknownKey -> 401; any other error -> 503 (store unavailable), never 200
//   - on success c.Set(ContextKey, client) and c.Next()
//   - never log the raw key
//
// TODO(ishay): implement. Until then it fails closed so it cannot be wired in by accident.
func Middleware(store KeyStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.AbortWithStatusJSON(500, gin.H{"error": gin.H{
			"message": "auth middleware not implemented",
			"type":    "gateway_error",
		}})
	}
}

// FromContext returns the authenticated client set by Middleware.
func FromContext(c *gin.Context) (*Client, bool) {
	v, ok := c.Get(ContextKey)
	if !ok {
		return nil, false
	}
	cl, ok := v.(*Client)
	return cl, ok
}
