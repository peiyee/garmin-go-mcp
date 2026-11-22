package garmin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakeJWT(exp time.Time) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]any{"alg": "RS256"}) + "." + enc(map[string]any{"exp": exp.Unix()}) + ".sig"
}

// fakeGarmin stands in for the Personal API: a token endpoint and one data
// endpoint.
type fakeGarmin struct {
	validKeys map[string]bool
	lifetime  time.Duration
	exchanges int
	accepted  map[string]bool // bearer tokens the data endpoint accepts
}

func newFake(t *testing.T) (*fakeGarmin, *httptest.Server) {
	f := &fakeGarmin{validKeys: map[string]bool{"key-1": true, "key-2": true}, lifetime: 24 * time.Hour, accepted: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+tokenPath, func(w http.ResponseWriter, r *http.Request) {
		key, ok := cutPrefix(r.Header.Get("Authorization"), "ApiKey ")
		if !ok || !f.validKeys[key] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.exchanges++
		tok := fakeJWT(time.Now().Add(f.lifetime)) + fmt.Sprint(f.exchanges)
		f.accepted[tok] = true
		fmt.Fprint(w, tok+"\n")
	})
	mux.HandleFunc("GET /userprofile-service/userprofile/settings", func(w http.ResponseWriter, r *http.Request) {
		tok, _ := cutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !f.accepted[tok] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"displayName":"runner42"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func cutPrefix(s, p string) (string, bool) {
	if len(s) < len(p) || s[:len(p)] != p {
		return "", false
	}
	return s[len(p):], true
}

func newTestClient(t *testing.T, srv *httptest.Server, key string) *Client {
	t.Helper()
	t.Setenv(KeyEnvVar, "")
	path := filepath.Join(t.TempDir(), "garmin", "key")
	if key != "" {
		if err := SaveKey(path, key); err != nil {
			t.Fatal(err)
		}
	}
	c := NewClient(path)
	c.BaseURL = srv.URL
	return c
}

func get(c *Client) error {
	_, err := c.Get(context.Background(), "/userprofile-service/userprofile/settings", nil)
	return err
}

func TestTokenIsCachedAcrossCalls(t *testing.T) {
	f, srv := newFake(t)
	c := newTestClient(t, srv, "key-1")
	for range 3 {
		if err := get(c); err != nil {
			t.Fatal(err)
		}
	}
	if f.exchanges != 1 {
		t.Fatalf("exchanges = %d, want 1", f.exchanges)
	}
}

func TestTokenNearExpiryIsRenewed(t *testing.T) {
	f, srv := newFake(t)
	f.lifetime = 30 * time.Minute // inside the renew window
	c := newTestClient(t, srv, "key-1")
	get(c)
	get(c)
	if f.exchanges != 2 {
		t.Fatalf("exchanges = %d, want 2", f.exchanges)
	}
}

func TestRevokedTokenIsReplacedOn401(t *testing.T) {
	f, srv := newFake(t)
	c := newTestClient(t, srv, "key-1")
	get(c)
	clear(f.accepted)
	if err := get(c); err != nil {
		t.Fatal(err)
	}
	if f.exchanges != 2 {
		t.Fatalf("exchanges = %d, want 2", f.exchanges)
	}
}

func TestNoKey(t *testing.T) {
	_, srv := newFake(t)
	c := newTestClient(t, srv, "")
	if err := get(c); !errors.Is(err, ErrNoKey) {
		t.Fatalf("got %v, want ErrNoKey", err)
	}
}

func TestRejectedKey(t *testing.T) {
	_, srv := newFake(t)
	c := newTestClient(t, srv, "expired-key")
	if err := get(c); !errors.Is(err, ErrKeyRejected) {
		t.Fatalf("got %v, want ErrKeyRejected", err)
	}
}

func TestEnvKeyOverridesFile(t *testing.T) {
	_, srv := newFake(t)
	c := newTestClient(t, srv, "expired-key")
	t.Setenv(KeyEnvVar, "key-2")
	if err := get(c); err != nil {
		t.Fatal(err)
	}
}

func TestKeyChangesTakeEffectImmediately(t *testing.T) {
	f, srv := newFake(t)
	c := newTestClient(t, srv, "key-1")
	get(c)

	// A new key (re-login) gets its own token.
	SaveKey(c.KeyPath, "key-2")
	if err := get(c); err != nil {
		t.Fatal(err)
	}
	if f.exchanges != 2 {
		t.Fatalf("exchanges = %d, want 2", f.exchanges)
	}

	// Deleting the key file (logout) stops calls even with a cached token.
	os.Remove(c.KeyPath)
	if err := get(c); !errors.Is(err, ErrNoKey) {
		t.Fatalf("after logout got %v, want ErrNoKey", err)
	}
}

func TestSaveKeyPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d", "key")
	if err := SaveKey(path, "  key-1\n"); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", st.Mode().Perm())
	}
	t.Setenv(KeyEnvVar, "")
	if k, _ := ResolveKey(path); k != "key-1" {
		t.Fatalf("key = %q", k)
	}
}
