package queue

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hibiken/asynq"
	"github.com/rpicx-open/backend/internal/service"
)

type WebhookTaskHandler struct {
	loader func(context.Context) ([]service.Webhook, error)
	sender *service.WebhookSender
}

func NewWebhookTaskHandler(loader func(context.Context) ([]service.Webhook, error), sender *service.WebhookSender) (*WebhookTaskHandler, error) {
	if loader == nil || sender == nil {
		return nil, errors.New("webhook task dependencies are required")
	}
	return &WebhookTaskHandler{loader: loader, sender: sender}, nil
}
func (h *WebhookTaskHandler) Handle(ctx context.Context, task *asynq.Task) error {
	var event service.WebhookEvent
	if err := json.Unmarshal(task.Payload(), &event); err != nil {
		return err
	}
	hooks, err := h.loader(ctx)
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		if err := h.sender.Send(ctx, hook, event); err != nil {
			return err
		}
	}
	return nil
}
