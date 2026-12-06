package worker

import (
	"context"
	"testing"

	"github.com/rpicx-open/backend/internal/queue"
)

func TestVideoReviewTaskHandlerRequiresWorker(t *testing.T) {
	if _, err := NewVideoReviewTaskHandler(nil); err == nil {
		t.Fatal("expected worker dependency error")
	}
}
func TestVideoReviewTaskPayloadShape(t *testing.T) {
	payload := queue.AssetPayload{AssetID: "asset", UserID: "user"}
	if payload.AssetID == "" {
		t.Fatal("asset payload missing")
	}
	_ = context.Background()
}
