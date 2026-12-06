package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestWebhookDispatcherDeliversUploadDeleteBlockEvents(t *testing.T) {
	var mu sync.Mutex
	types := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event WebhookEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		types = append(types, event.Type)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	dispatcher := NewWebhookDispatcher(NewWebhookSenderSkipValidation(server.Client(), 1, 0), []Webhook{{URL: server.URL, Secret: "secret", Enabled: true}})
	ctx := context.Background()
	if err := dispatcher.AssetUploaded(ctx, "a", "u", nil); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.AssetDeleted(ctx, "a", "u", nil); err != nil {
		t.Fatal(err)
	}
	if err := dispatcher.AssetBlocked(ctx, "a", "u", nil); err != nil {
		t.Fatal(err)
	}
	if len(types) != 3 || types[0] != "asset.uploaded" || types[1] != "asset.deleted" || types[2] != "asset.blocked" {
		t.Fatalf("types=%v", types)
	}
}
