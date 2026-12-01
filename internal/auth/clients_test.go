package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

func testStore(t *testing.T) *StaticKeyStore {
	t.Helper()
	s, err := NewStaticKeyStore([]KeyEntry{
		{KeySHA256: HashKey("key-a"), Client: Client{ID: "client-a"}},
		{KeySHA256: HashKey("key-b"), Client: Client{ID: "client-b"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHashKey_IsDeterministicHexSHA256(t *testing.T) {
	const abc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashKey("abc"); got != abc {
		t.Fatalf("HashKey(abc) = %s, want %s", got, abc)
	}
}

func TestNewStaticKeyStore_RejectsBadConfig(t *testing.T) {
	h := HashKey("k")
	cases := map[string][]KeyEntry{
		"empty":          nil,
		"empty id":       {{KeySHA256: h}},
		"not hex":        {{KeySHA256: "k", Client: Client{ID: "a"}}},
		"duplicate hash": {{KeySHA256: h, Client: Client{ID: "a"}}, {KeySHA256: h, Client: Client{ID: "b"}}},
		"duplicate id":   {{KeySHA256: h, Client: Client{ID: "a"}}, {KeySHA256: HashKey("x"), Client: Client{ID: "a"}}},
	}
	for name, entries := range cases {
		if _, err := NewStaticKeyStore(entries); err == nil {
			t.Errorf("%s: want error, got nil", name)
		}
	}
}

func TestLookup(t *testing.T) {
	s := testStore(t)
	cl, err := s.Lookup(context.Background(), "key-b")
	if err != nil || cl.ID != "client-b" {
		t.Fatalf("Lookup(key-b) = %v, %v", cl, err)
	}
	if _, err := s.Lookup(context.Background(), "nope"); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("unknown key: err = %v, want ErrUnknownKey", err)
	}
}

func TestLookup_ConcurrentCallsAreRaceFree(t *testing.T) {
	s := testStore(t)
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.Lookup(context.Background(), "key-a")
		}()
	}
	wg.Wait()
}

type failingStore struct{}

func (failingStore) Lookup(context.Context, string) (*Client, error) {
	return nil, errors.New("redis down")
}

// serve runs one request with the given Authorization header through Middleware and reports
// the status and the client ID the handler saw ("" if the handler did not run).
func serve(store KeyStore, authz string) (int, string) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	seen := ""
	r.GET("/", Middleware(store), func(c *gin.Context) {
		cl, _ := FromContext(c)
		seen = cl.ID
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, seen
}

func TestMiddleware(t *testing.T) {
	s := testStore(t)
	cases := []struct {
		name, authz string
		store       KeyStore
		code        int
		client      string
	}{
		{"valid key", "Bearer key-a", s, 200, "client-a"},
		{"no header", "", s, 401, ""},
		{"empty bearer", "Bearer ", s, 401, ""},
		{"wrong scheme", "Basic key-a", s, 401, ""},
		{"raw key without scheme", "key-a", s, 401, ""},
		{"unknown key", "Bearer nope", s, 401, ""},
		{"store error", "Bearer key-a", failingStore{}, 503, ""},
	}
	for _, tc := range cases {
		code, client := serve(tc.store, tc.authz)
		if code != tc.code || client != tc.client {
			t.Errorf("%s: got %d %q, want %d %q", tc.name, code, client, tc.code, tc.client)
		}
	}
}
