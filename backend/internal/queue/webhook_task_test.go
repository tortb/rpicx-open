package queue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/rpicx-open/backend/internal/service"
)

func TestWebhookTaskHandlerDeliversEvent(t *testing.T) {
	received := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	handler, err := NewWebhookTaskHandler(func(context.Context) ([]service.Webhook, error) {
		return []service.Webhook{{URL: server.URL, Secret: "secret", Enabled: true}}, nil
	}, service.NewWebhookSenderSkipValidation(server.Client(), 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(service.WebhookEvent{ID: "e", Type: "asset.uploaded", Timestamp: 1})
	if err := handler.Handle(context.Background(), asynq.NewTask(TaskWebhook, data)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
	default:
		t.Fatal("webhook was not delivered")
	}
}
