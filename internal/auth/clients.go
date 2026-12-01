// Package auth identifies which client (service or team) is calling the gateway.
//
// Keys are declared in config as SHA-256 digests. The raw key is never stored, logged or used
// as a label: everything downstream (rate-limit keys, budget keys, metric labels, logs) sees
// only Client.ID. See docs/real-traffic-plan.md, step 2.
package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// ErrUnknownKey is returned when the presented key does not match any client.
var ErrUnknownKey = errors.New("unknown api key")

// ContextKey is the gin context key under which the authenticated *Client is stored.
const ContextKey = "gateway_client"

// Client is one caller of the gateway (for example "summary-engine").
//
// ID is stable and NOT secret: it is what goes into metric labels, Redis keys and logs.
// The API key itself is never stored in plain text and never logged.
type Client struct {
	ID   string `mapstructure:"id"`
	Name string `mapstructure:"name"`

	// The fields below are declared for steps 3-4 of the plan and are not enforced yet.

	// Budget per budget period, in micro-USD (1 USD = 1_000_000). See decision D4 in the plan.
	BudgetMicroUSD int64 `mapstructure:"budget_micro_usd"`

	RequestsPerMinute int64 `mapstructure:"requests_per_minute"`
	TokensPerMinute   int64 `mapstructure:"tokens_per_minute"`

	// AllowedModels restricts which models (gateway names, e.g. "gpt-4o-mini") the client may call.
	// Empty means "all configured models".
	AllowedModels []string `mapstructure:"allowed_models"`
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
// A fast hash is fine here because gateway keys are long random strings (generate them with
// `openssl rand -hex 32`): there is no dictionary to try, so brute force over 256 bits is
// hopeless however fast each guess is. Passwords are low-entropy and guessable, which is why
// they need a slow KDF (bcrypt/argon2) instead.
func HashKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

// StaticKeyStore is a KeyStore built from config at startup (decision D7: config now, Redis/DB later).
//
// byHash is written only in NewStaticKeyStore and read-only afterwards. Concurrent reads of a
// Go map are safe as long as nothing writes, so Lookup needs no mutex.
type StaticKeyStore struct {
	byHash map[string]*Client
}

// NewStaticKeyStore builds the lookup map. It refuses to build an empty store, entries with an
// empty ID or a malformed hash, and duplicate hashes or IDs, so a bad config stops startup
// instead of locking clients out (or letting two clients share one identity) at request time.
func NewStaticKeyStore(entries []KeyEntry) (*StaticKeyStore, error) {
	if len(entries) == 0 {
		return nil, errors.New("no clients configured (add at least one entry under clients)")
	}
	byHash := make(map[string]*Client, len(entries))
	ids := make(map[string]bool, len(entries))
	for i, e := range entries {
		if e.Client.ID == "" {
			return nil, fmt.Errorf("clients[%d]: id is empty", i)
		}
		h := strings.ToLower(e.KeySHA256)
		if b, err := hex.DecodeString(h); err != nil || len(b) != sha256.Size {
			return nil, fmt.Errorf("client %q: key_sha256 must be 64 hex characters", e.Client.ID)
		}
		if ids[e.Client.ID] {
			return nil, fmt.Errorf("client %q: duplicate id", e.Client.ID)
		}
		if _, dup := byHash[h]; dup {
			return nil, fmt.Errorf("client %q: key_sha256 already used by another client", e.Client.ID)
		}
		cl := e.Client
		byHash[h] = &cl
		ids[cl.ID] = true
	}
	return &StaticKeyStore{byHash: byHash}, nil
}

// Lookup implements KeyStore.
//
// No constant-time compare: the map is keyed by SHA-256(rawKey), so any timing difference
// leaks information about the hash, not the key. An attacker cannot steer the hash toward a
// stored one byte by byte, so there is nothing to learn from it.
func (s *StaticKeyStore) Lookup(_ context.Context, rawKey string) (*Client, error) {
	if cl, ok := s.byHash[HashKey(rawKey)]; ok {
		return cl, nil
	}
	return nil, ErrUnknownKey
}

// Middleware authenticates "Authorization: Bearer <key>" and stores the *Client in the context.
//
// Missing, malformed or unknown key -> 401. Any other store error -> 503: an outage of the key
// store must never let requests through (fail closed), and a 401 would tell well-behaved
// clients their key is bad when it is not. The raw key is never logged or echoed back.
func Middleware(store KeyStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			abort(c, http.StatusUnauthorized, "missing or malformed Authorization header, expected: Bearer <key>", "invalid_request_error")
			return
		}
		cl, err := store.Lookup(c.Request.Context(), key)
		switch {
		case errors.Is(err, ErrUnknownKey):
			abort(c, http.StatusUnauthorized, "invalid api key", "invalid_request_error")
			return
		case err != nil:
			abort(c, http.StatusServiceUnavailable, "key store unavailable", "gateway_error")
			return
		}
		c.Set(ContextKey, cl)
		c.Next()
	}
}

func abort(c *gin.Context, status int, msg, typ string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": msg, "type": typ}})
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
