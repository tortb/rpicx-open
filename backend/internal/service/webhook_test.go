package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebhookRetriesAndSignsPayload(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		body, _ := io.ReadAll(r.Body)
		if !VerifyWebhookSignature("secret", body, r.Header.Get("X-Webhook-Signature")) {
			t.Fatal("invalid signature")
		}
		if attempts.Load() < 2 {
			http.Error(w, "retry", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	sender := NewWebhookSenderSkipValidation(server.Client(), 3, time.Millisecond)
	err := sender.Send(context.Background(), Webhook{URL: server.URL, Secret: "secret", Enabled: true}, WebhookEvent{ID: "event-1", Type: "asset.uploaded", Timestamp: time.Now().Unix(), Data: map[string]interface{}{"name": "photo.jpg"}})
	if err != nil || attempts.Load() != 2 {
		t.Fatalf("err=%v attempts=%d", err, attempts.Load())
	}
}
func TestWebhookRequiresConfiguration(t *testing.T) {
	sender := NewWebhookSenderSkipValidation(nil, 1, 0)
	if err := sender.Send(context.Background(), Webhook{}, WebhookEvent{}); err == nil {
		t.Fatal("expected configuration error")
	}
	_ = strings.Builder{}
}

func TestWebhookSignatureCoversTimestamp(t *testing.T) {
	now := time.Now().Unix()
	body := []byte(fmt.Sprintf(`{"id":"event-1","type":"asset.uploaded","asset_id":"","user_id":"","timestamp":%d}`, now))
	signature := signWebhook("secret", now, body)
	if !VerifyWebhookSignature("secret", body, signature) {
		t.Fatal("valid signature rejected")
	}
	tampered := []byte(fmt.Sprintf(`{"id":"event-1","type":"asset.uploaded","asset_id":"","user_id":"","timestamp":%d}`, now+1))
	if VerifyWebhookSignature("secret", tampered, signature) {
		t.Fatal("signature accepted after timestamp tampering")
	}
}

func TestWebhookSignatureRejectsStaleTimestamp(t *testing.T) {
	stale := time.Now().Add(-10 * time.Minute).Unix()
	body := []byte(fmt.Sprintf(`{"id":"event-1","type":"asset.uploaded","asset_id":"","user_id":"","timestamp":%d}`, stale))
	signature := signWebhook("secret", stale, body)
	if VerifyWebhookSignature("secret", body, signature) {
		t.Fatal("stale signature accepted")
	}
}

func TestWebhookDefaultClientRejectsRedirect(t *testing.T) {
	sender := NewWebhookSender(nil, 1, time.Millisecond)
	if sender.client.CheckRedirect == nil {
		t.Fatal("redirect policy is not configured")
	}
	if err := sender.client.CheckRedirect(&http.Request{}, []*http.Request{{}}); err != http.ErrUseLastResponse {
		t.Fatalf("unexpected redirect policy: %v", err)
	}
}
