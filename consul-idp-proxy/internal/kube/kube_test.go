package kube

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fakeAPI is a Secrets endpoint of one namespace. beforeCreate, when set, runs before a create is
// applied, so a test can simulate another replica creating the Secret first.
type fakeAPI struct {
	mu           sync.Mutex
	secrets      map[string]secret
	creates      int
	beforeCreate func()
	status       int // when not zero, every request answers with it
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
		return
	}
	const prefix = "/api/v1/namespaces/ns/secrets"
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, prefix+"/"):
		s, ok := f.secrets[strings.TrimPrefix(r.URL.Path, prefix+"/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(s)
	case r.Method == http.MethodPost && r.URL.Path == prefix:
		var s secret
		_ = json.NewDecoder(r.Body).Decode(&s)
		if f.beforeCreate != nil {
			f.beforeCreate()
			f.beforeCreate = nil
		}
		if _, ok := f.secrets[s.Metadata.Name]; ok {
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.creates++
		f.secrets[s.Metadata.Name] = s
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(s)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newClient(t *testing.T, f *fakeAPI) *Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return &Client{Base: u, Namespace: "ns", Token: "tok", HTTP: srv.Client()}
}

func TestSharedKeyCreatesAndReuses(t *testing.T) {
	f := &fakeAPI{secrets: map[string]secret{}}
	c := newClient(t, f)

	v1, created, err := c.SharedKey(context.Background(), "k", "cookie-secret", map[string]string{"app": "consul"})
	if err != nil || !created || len(v1) != keyLength {
		t.Fatalf("first call: %q %v %v", v1, created, err)
	}
	if got := f.secrets["k"].Metadata.Labels; got["app"] != "consul" || got["app.kubernetes.io/created-by"] != createdByLabel {
		t.Errorf("labels %v", got)
	}
	v2, created, err := c.SharedKey(context.Background(), "k", "cookie-secret", nil)
	if err != nil || created || v2 != v1 {
		t.Fatalf("second call must reuse the key: %q %v %v", v2, created, err)
	}
	if f.creates != 1 {
		t.Errorf("creates = %d", f.creates)
	}
}

func TestSharedKeyConcurrentCreateUsesTheOtherValue(t *testing.T) {
	const other = "0123456789abcdef0123456789abcdef-other-replica"
	f := &fakeAPI{secrets: map[string]secret{}}
	f.beforeCreate = func() {
		f.secrets["k"] = secret{Metadata: secretMeta{Name: "k"}, Data: map[string][]byte{"cookie-secret": []byte(other)}}
	}
	c := newClient(t, f)

	v, created, err := c.SharedKey(context.Background(), "k", "cookie-secret", nil)
	if err != nil || created || v != other {
		t.Fatalf("got %q %v %v, want the value of the other replica", v, created, err)
	}
}

func TestSharedKeyRejectsForeignSecret(t *testing.T) {
	for name, data := range map[string]map[string][]byte{
		"no key":    {"other": []byte("x")},
		"too short": {"cookie-secret": []byte("short")},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeAPI{secrets: map[string]secret{"k": {Metadata: secretMeta{Name: "k"}, Data: data}}}
			c := newClient(t, f)
			if _, _, err := c.SharedKey(context.Background(), "k", "cookie-secret", nil); err == nil {
				t.Fatal("expected an error")
			}
			if f.creates != 0 {
				t.Error("an existing Secret must not be overwritten")
			}
		})
	}
}

func TestSharedKeyAPIError(t *testing.T) {
	f := &fakeAPI{secrets: map[string]secret{}, status: http.StatusForbidden}
	c := newClient(t, f)
	_, _, err := c.SharedKey(context.Background(), "k", "cookie-secret", nil)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected HTTP 403 in the error, got %v", err)
	}
}
