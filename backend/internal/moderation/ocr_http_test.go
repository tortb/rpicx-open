package moderation

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPTextOCR(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Fatal("missing OCR authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"contains secret"}`))
	}))
	defer server.Close()
	provider, err := NewHTTPTextOCR(server.URL, "token", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	text, err := provider.ExtractText([]byte("jpeg"))
	if err != nil || text != "contains secret" {
		t.Fatalf("text=%q err=%v", text, err)
	}
}
func TestHTTPTextOCRRejectsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "bad", http.StatusBadGateway) }))
	defer server.Close()
	provider, _ := NewHTTPTextOCR(server.URL, "token", server.Client())
	if _, err := provider.ExtractText(nil); err == nil {
		t.Fatal("expected OCR error")
	}
}
