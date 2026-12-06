package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

// A1 回归：邮箱未被提供方断言为已验证时，即使客户端带上 confirm_link 标记
// 也不得挂接到站内已有账号 —— 否则任何人把受害者邮箱加进自己的第三方账号
// （GitHub 允许添加不验证的邮箱）即可接管该账号。
func TestLinkExternalIdentityRefusesUnverifiedEmailTakeover(t *testing.T) {
	victim := uuid.New()
	store := &linkStore{emailUser: victim}
	identity := ExternalIdentity{Provider: "github", ProviderID: "attacker-1", Email: "victim@example.com", EmailVerified: false}

	result, err := LinkExternalIdentity(store, identity, true)
	if !errors.Is(err, ErrEmailConflict) {
		t.Fatalf("unverified email must not link to an existing account, got %v", err)
	}
	if !result.RequiresConfirmation || result.UserID != victim {
		t.Fatalf("must fall back to confirmation flow, got %+v", result)
	}
	if store.count != 0 {
		t.Fatalf("no identity may be created, got %d", store.count)
	}
}

// 已验证邮箱（Google 的 email_verified / GitHub 的 verified 邮箱）保留原有挂接行为。
func TestLinkExternalIdentityLinksVerifiedEmail(t *testing.T) {
	owner := uuid.New()
	store := &linkStore{emailUser: owner}
	result, err := LinkExternalIdentity(store, ExternalIdentity{Provider: "google", ProviderID: "g-1", Email: "owner@example.com", EmailVerified: true}, true)
	if err != nil {
		t.Fatalf("verified email must link: %v", err)
	}
	if result.UserID != owner || store.count != 1 {
		t.Fatalf("result=%+v identities=%d", result, store.count)
	}
}

func gitHubMockProvider(t *testing.T, userPayload, emailsPayload string) *GitHubProvider {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token"}`))
		case "/user":
			_, _ = w.Write([]byte(userPayload))
		case "/user/emails":
			_, _ = w.Write([]byte(emailsPayload))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	provider, err := NewGitHubProvider(GitHubConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback", HTTPClient: &http.Client{Transport: rewriteTransport{base: server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

// A1 回归：/user 返回的公开邮箱若不在 /user/emails 的已验证集合内，
// 身份必须标记为未验证（后续走邮箱验证码流程，而不是按邮箱匹配账号）。
func TestGitHubCallbackMarksUnverifiedProfileEmail(t *testing.T) {
	provider := gitHubMockProvider(t,
		`{"id":42,"name":"Attacker","email":"victim@example.com"}`,
		`[{"email":"victim@example.com","primary":false,"verified":false}]`)
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	identity, err := provider.Callback(context.Background(), store, "state", "code")
	if err != nil {
		t.Fatalf("callback should succeed with an unverified email: %v", err)
	}
	if identity.Email != "victim@example.com" {
		t.Fatalf("email = %q", identity.Email)
	}
	if identity.EmailVerified {
		t.Fatal("GitHub profile email absent from the verified list must not be trusted")
	}
	serialized, _ := json.Marshal(identity)
	if len(serialized) == 0 {
		t.Fatal("identity must stay serialisable for the pending flow")
	}
}

// A1 回归：没有公开邮箱时回落到「已验证主邮箱」，该邮箱可标记为已验证。
func TestGitHubCallbackAcceptsVerifiedPrimaryEmail(t *testing.T) {
	provider := gitHubMockProvider(t,
		`{"id":42,"name":"Owner"}`,
		`[{"email":"Other@Example.com","primary":false,"verified":true},{"email":"owner@example.com","primary":true,"verified":true}]`)
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	identity, err := provider.Callback(context.Background(), store, "state", "code")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Email != "owner@example.com" || !identity.EmailVerified {
		t.Fatalf("identity=%+v", identity)
	}
}

// 邮箱接口不可用时不得凭空信任公开邮箱：只能降级为未验证。
func TestGitHubCallbackFailsClosedWhenEmailAPIUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_, _ = w.Write([]byte(`{"access_token":"token"}`))
		case "/user":
			_, _ = w.Write([]byte(`{"id":42,"email":"someone@example.com"}`))
		default:
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer server.Close()
	provider, err := NewGitHubProvider(GitHubConfig{ClientID: "c", ClientSecret: "s", RedirectURL: "https://app.test/callback", HTTPClient: &http.Client{Transport: rewriteTransport{base: server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	identity, err := provider.Callback(context.Background(), store, "state", "code")
	if err != nil {
		t.Fatalf("provider outage must degrade, not hard-fail: %v", err)
	}
	if identity.EmailVerified {
		t.Fatal("无法核验验证状态时必须按未验证处理")
	}
}
