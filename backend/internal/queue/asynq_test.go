package queue

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestQueueConfiguration(t *testing.T) {
	if _, err := NewClient(Config{}); err == nil {
		t.Fatal("expected redis address error")
	}
	mux := asynq.NewServeMux()
	if _, err := NewWorker(Config{}, mux); err == nil {
		t.Fatal("expected worker address error")
	}
}

func TestAssetPayloadRoundTrip(t *testing.T) {
	payload := AssetPayload{AssetID: "asset-1", UserID: "user-1"}
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	task := asynq.NewTask(TaskImageProcess, data, asynq.Timeout(time.Minute))
	got, err := DecodeAssetPayload(task)
	if err != nil || got != payload {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	_ = context.Background()
}
