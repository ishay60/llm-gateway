package cache

import "testing"

// Found while reading for the real-traffic plan. Both matter as soon as there is concurrency.

func TestMemoryCache_ConcurrentGetSetIsSafe(t *testing.T) {
	t.Skip("TODO: MemoryCache has no mutex and is the fallback when Redis is down; 100 goroutines Get/Set " +
		"under -race must not report a race or 'concurrent map writes'")
}

func TestCacheKey_IsScopedPerClient(t *testing.T) {
	t.Skip("TODO: identical requests from two different clients must not share a cache entry " +
		"(generateKey today has no client component)")
}

func TestCacheHitCounters_AreAtomic(t *testing.T) {
	t.Skip("TODO: hits/misses are plain int64 ++ in both caches; use sync/atomic and check under -race")
}

func TestCachedResponseIsNotMutatedByCaller(t *testing.T) {
	t.Skip("TODO: MemoryCache stores the response pointer; proxy then sets LatencyMS/Cost on it")
}
