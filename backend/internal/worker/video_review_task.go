package worker

import (
	"context"
	"errors"

	"github.com/rpicx-open/backend/internal/queue"
)

type VideoReviewTaskHandler struct{ worker *VideoReviewWorker }

func NewVideoReviewTaskHandler(worker *VideoReviewWorker) (*VideoReviewTaskHandler, error) {
	if worker == nil {
		return nil, errors.New("video review worker is required")
	}
	return &VideoReviewTaskHandler{worker: worker}, nil
}
func (h *VideoReviewTaskHandler) Handle(ctx context.Context, payload queue.AssetPayload) error {
	return h.worker.Process(ctx, payload)
}
