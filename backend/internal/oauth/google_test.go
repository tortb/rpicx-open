package oauth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGoogleBeginUsesStateAndPKCE(t *testing.T) {
	provider, err := NewGoogleProvider(GoogleConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/oauth/google/callback"})
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryState{}
	authorization, err := provider.Begin(store)
	if err != nil {
		t.Fatal(err)
	}
	query, _ := url.Parse(authorization.URL)
	if query.Query().Get("state") == "" || query.Query().Get("code_challenge") == "" || query.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("query=%v", query.Query())
	}
}

func signedGoogleIDToken(t *testing.T, key *rsa.PrivateKey, kid string, emailVerified bool) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"alg":"RS256","kid":%q,"typ":"JWT"}`, kid)))
	claims := fmt.Sprintf(`{"sub":"google-1","email":"user@example.com","name":"User","email_verified":%t,"iss":"https://accounts.google.com","aud":"client","exp":%d,"iat":%d}`, emailVerified, time.Now().Add(time.Hour).Unix(), time.Now().Add(-time.Minute).Unix())
	payload := base64.RawURLEncoding.EncodeToString([]byte(claims))
	signingInput := header + "." + payload
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func TestGoogleCallbackValidatesIDTokenClaims(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	token := signedGoogleIDToken(t, key, "kid-1", true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"access","id_token":"` + token + `"}`))
		case "/keys":
			n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
			_, _ = w.Write([]byte(fmt.Sprintf(`{"keys":[{"kid":"kid-1","kty":"RSA","alg":"RS256","n":%q,"e":"AQAB"}]}`, n)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider, _ := NewGoogleProvider(GoogleConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback", TokenURL: server.URL + "/token", JWKSURL: server.URL + "/keys", HTTPClient: server.Client()})
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	identity, err := provider.Callback(context.Background(), store, "state", "code")
	if err != nil || identity.ProviderID != "google-1" || identity.Email != "user@example.com" {
		t.Fatalf("identity=%+v err=%v", identity, err)
	}
}

func TestGoogleCallbackRejectsUnverifiedEmail(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	token := signedGoogleIDToken(t, key, "kid-1", false)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"id_token":"` + token + `"}`))
			return
		}
		n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
		_, _ = w.Write([]byte(fmt.Sprintf(`{"keys":[{"kid":"kid-1","kty":"RSA","alg":"RS256","n":%q,"e":"AQAB"}]}`, n)))
	}))
	defer server.Close()
	provider, _ := NewGoogleProvider(GoogleConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://app.test/callback", TokenURL: server.URL + "/token", JWKSURL: server.URL + "/keys", HTTPClient: server.Client()})
	store := &memoryState{}
	_ = store.SaveState("state", "verifier")
	if _, err := provider.Callback(context.Background(), store, "state", "code"); err != ErrInvalidGoogleToken {
		t.Fatalf("err=%v", err)
	}
	_ = strings.TrimSpace
	_ = json.Valid
}
