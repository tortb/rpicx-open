package oauth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestOAuthHandlerReturnsNotFoundForUnconfiguredProvider(t *testing.T) {
	handler := NewOAuthHandler(nil, nil, nil, nil, &memoryState{}, nil, nil)
	recorder := httptest.NewRecorder()
	handler.BeginGoogle(recorder, httptest.NewRequest(http.MethodGet, "/oauth/google", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status=%d", recorder.Code)
	}
}
func TestOAuthHandlerBeginRedirectsToProvider(t *testing.T) {
	provider, err := NewGitHubProvider(GitHubConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback"})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewOAuthHandler(GithubAdapter{Provider: provider}, GithubAdapter{Provider: provider}, nil, nil, &memoryState{}, nil, nil)
	recorder := httptest.NewRecorder()
	handler.BeginGitHub(recorder, httptest.NewRequest(http.MethodGet, "/oauth/github", nil))
	if recorder.Code != http.StatusFound || !strings.Contains(recorder.Header().Get("Location"), "code_challenge_method=S256") {
		t.Fatalf("status=%d location=%q", recorder.Code, recorder.Header().Get("Location"))
	}
}

func TestCompleteLinkBindsIdentityAndRedirects(t *testing.T) {
	store := &linkStore{}
	handler := NewOAuthHandler(nil, nil, nil, nil, &memoryState{}, store, nil)
	handler.FrontendBaseURL = "https://app.test"
	recorder := httptest.NewRecorder()
	handler.completeLink(recorder, httptest.NewRequest(http.MethodGet, "/oauth/github/callback", nil),
		uuid.New(), ExternalIdentity{Provider: "github", ProviderID: "123", Email: "user@example.com"})
	if recorder.Code != http.StatusFound {
		t.Fatalf("status=%d", recorder.Code)
	}
	if !strings.Contains(recorder.Header().Get("Location"), "oauth_bound=github") {
		t.Fatalf("location=%q", recorder.Header().Get("Location"))
	}
	if store.count != 1 {
		t.Fatalf("identity not created, count=%d", store.count)
	}
}

func TestCompleteLinkRejectsCrossAccountIdentity(t *testing.T) {
	store := &linkStore{emailUser: uuid.New()} // 邮箱已被其他账号占用
	handler := NewOAuthHandler(nil, nil, nil, nil, &memoryState{}, store, nil)
	handler.FrontendBaseURL = "https://app.test"
	recorder := httptest.NewRecorder()
	handler.completeLink(recorder, httptest.NewRequest(http.MethodGet, "/oauth/github/callback", nil),
		uuid.New(), ExternalIdentity{Provider: "github", ProviderID: "123", Email: "user@example.com"})
	if !strings.Contains(recorder.Header().Get("Location"), "oauth_error") {
		t.Fatalf("expected oauth_error redirect, location=%q", recorder.Header().Get("Location"))
	}
}
