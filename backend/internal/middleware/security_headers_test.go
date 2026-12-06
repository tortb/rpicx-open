package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersAndCORS(t *testing.T) {
	handler := SecurityHeaders(SecurityHeadersConfig{AllowedOrigins: []string{"https://app.example.test"}, HSTS: true}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://app.example.test")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	for _, header := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Strict-Transport-Security", "Access-Control-Allow-Origin"} {
		if recorder.Header().Get(header) == "" {
			t.Fatalf("missing header %s", header)
		}
	}
}
func TestSecurityHeadersRejectsUnknownOrigin(t *testing.T) {
	handler := SecurityHeaders(SecurityHeadersConfig{AllowedOrigins: []string{"https://app.example.test"}}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next should not be called") }))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://evil.example.test")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d", recorder.Code)
	}
}
func TestSecurityHeadersLimitsBody(t *testing.T) {
	handler := SecurityHeaders(SecurityHeadersConfig{MaxBodyBytes: 3}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := make([]byte, 4)
		_, err := r.Body.Read(data)
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusRequestEntityTooLarge)
	}))
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("1234"))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d", recorder.Code)
	}
}
func TestSecurityHeadersHandlesPreflight(t *testing.T) {
	handler := SecurityHeaders(SecurityHeadersConfig{AllowedOrigins: []string{"https://app.example.test"}}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next should not be called") }))
	request := httptest.NewRequest(http.MethodOptions, "/", nil)
	request.Header.Set("Origin", "https://app.example.test")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status=%d", recorder.Code)
	}
}
