package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func testRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}
func TestRequireJWTAcceptsAccessToken(t *testing.T) {
	key := testRSAKey(t)
	userID := uuid.New()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": userID.String(), "type": "access", "iss": "test"}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	received := uuid.Nil
	handler := RequireJWTWithKey(&key.PublicKey, "test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = UserID(r)
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || received != userID {
		t.Fatalf("status=%d user=%s", recorder.Code, received)
	}
}
func TestRequireJWTRejectsRefreshToken(t *testing.T) {
	key := testRSAKey(t)
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": uuid.NewString(), "type": "refresh", "iss": "test"}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	handler := RequireJWTWithKey(&key.PublicKey, "test", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler should not be called") }))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", recorder.Code)
	}
}

// Spec 12：不再有任何路径允许用 query 参数携带 access_token（SSE 改走 Authorization 头），
// 令牌因此不会出现在 URL / 访问日志 / Referer 里。
func TestRequireJWTRejectsQueryTokenEverywhere(t *testing.T) {
	key := testRSAKey(t)
	userID := uuid.New()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": userID.String(), "type": "access", "iss": "test"}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	handler := RequireJWTWithKey(&key.PublicKey, "test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	for _, path := range []string{"/api/v1/events/assets", "/api/v1/assets"} {
		request := httptest.NewRequest(http.MethodGet, path+"?access_token="+token, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s: query 令牌必须被拒，status=%d", path, recorder.Code)
		}
	}
}
