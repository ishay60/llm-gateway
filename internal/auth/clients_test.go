package auth

import "testing"

// Each test names one guarantee. Remove the t.Skip and write the body when implementing step 2.

func TestHashKey_IsDeterministicHexSHA256(t *testing.T) {
	t.Skip("TODO: HashKey(\"abc\") equals the known SHA-256 hex digest of \"abc\"")
}

func TestNewStaticKeyStore_RejectsDuplicateHashOrClientID(t *testing.T) {
	t.Skip("TODO: two entries with the same key hash, or the same client ID, return an error")
}

func TestLookup_UnknownKeyReturnsErrUnknownKey(t *testing.T) {
	t.Skip("TODO: errors.Is(err, ErrUnknownKey) for a key that is not configured")
}

func TestLookup_ConcurrentCallsAreRaceFree(t *testing.T) {
	t.Skip("TODO: 100 goroutines call Lookup; run with -race; no data race reported")
}

func TestMiddleware_MissingOrMalformedHeaderIs401(t *testing.T) {
	t.Skip("TODO: no header, 'Bearer ' with empty key, and 'Basic x' all return 401")
}

func TestMiddleware_StoreErrorIs503NotAllowed(t *testing.T) {
	t.Skip("TODO: a KeyStore that returns a non-ErrUnknownKey error yields 503 and the handler is not called")
}

func TestMiddleware_SetsClientInContext(t *testing.T) {
	t.Skip("TODO: downstream handler sees FromContext(c) == the configured client")
}

func TestMiddleware_NeverLogsRawKey(t *testing.T) {
	t.Skip("TODO: with a zap observer core, no log entry contains the raw key string")
}
