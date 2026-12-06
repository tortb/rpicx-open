package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type memoryState struct{ values map[string]string }

func (m *memoryState) SaveState(state, verifier string) error {
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[state] = verifier
	return nil
}
func (m *memoryState) ConsumeState(state string) (string, error) {
	verifier := m.values[state]
	delete(m.values, state)
	if verifier == "" {
		return "", ErrInvalidState
	}
	return verifier, nil
}
func TestGitHubBeginUsesStateAndPKCE(t *testing.T) {
	provider, err := NewGitHubProvider(GitHubConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/oauth/github/callback"})
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryState{}
	authorization, err := provider.Begin(store)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authorization.URL)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("state") == "" || query.Get("code_challenge") == "" || query.Get("code_challenge_method") != "S256" {
		t.Fatalf("query=%v", query)
	}
}
func TestGitHubCallbackRejectsStateReplay(t *testing.T) {
	provider, _ := NewGitHubProvider(GitHubConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback"})
	store := &memoryState{}
	if _, err := provider.Callback(context.Background(), store, "missing", "code"); err != ErrInvalidState {
		t.Fatalf("err=%v", err)
	}
}
func TestGitHubCallbackUsesMockHTTPForTokenAndUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login/oauth/access_token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token"}`))
			return
		}
		if r.URL.Path == "/user" {
			_, _ = w.Write([]byte(`{"id":42,"name":"Test","email":"test@example.com"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	provider, _ := NewGitHubProvider(GitHubConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback", HTTPClient: &http.Client{Transport: rewriteTransport{base: server.URL}}})
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	identity, err := provider.Callback(context.Background(), store, "state", "code")
	if err != nil || identity.ProviderID != "42" || identity.Email != "test@example.com" {
		t.Fatalf("identity=%+v err=%v", identity, err)
	}
}

type rewriteTransport struct{ base string }

func (t rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.URL.Scheme = "http"
	parsed, _ := url.Parse(t.base)
	clone.URL.Host = parsed.Host
	clone.URL.Path = strings.TrimPrefix(clone.URL.Path, "")
	return http.DefaultTransport.RoundTrip(clone)
}
