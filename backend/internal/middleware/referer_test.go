package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRefererGuardBlocksDenyAndAllowsConfiguredHost(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := RefererGuard(RefererPolicy{Allow: []string{"example.com"}, Deny: []string{"bad.example.com"}}, next)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Referer", "https://bad.example.com/page")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("blocked status=%d", recorder.Code)
	}
	request.Header.Set("Referer", "https://www.example.com/page")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("allowed status=%d", recorder.Code)
	}
}
