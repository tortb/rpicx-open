package service

import (
	"context"
	"fmt"
	"time"
)

type WebhookDispatcher struct {
	sender *WebhookSender
	hooks  []Webhook
}

func NewWebhookDispatcher(sender *WebhookSender, hooks []Webhook) *WebhookDispatcher {
	return &WebhookDispatcher{sender: sender, hooks: hooks}
}

func (d *WebhookDispatcher) Dispatch(ctx context.Context, event WebhookEvent) error {
	if d == nil || d.sender == nil {
		return nil
	}
	for _, hook := range d.hooks {
		if !hook.Enabled {
			continue
		}
		if err := d.sender.Send(ctx, hook, event); err != nil {
			return fmt.Errorf("dispatch webhook %s: %w", event.Type, err)
		}
	}
	return nil
}

func (d *WebhookDispatcher) AssetUploaded(ctx context.Context, assetID, userID string, data map[string]interface{}) error {
	return d.Dispatch(ctx, WebhookEvent{ID: fmt.Sprintf("asset-uploaded-%s-%d", assetID, time.Now().UnixNano()), Type: "asset.uploaded", AssetID: assetID, UserID: userID, Timestamp: time.Now().Unix(), Data: data})
}
func (d *WebhookDispatcher) AssetDeleted(ctx context.Context, assetID, userID string, data map[string]interface{}) error {
	return d.Dispatch(ctx, WebhookEvent{ID: fmt.Sprintf("asset-deleted-%s-%d", assetID, time.Now().UnixNano()), Type: "asset.deleted", AssetID: assetID, UserID: userID, Timestamp: time.Now().Unix(), Data: data})
}
func (d *WebhookDispatcher) AssetBlocked(ctx context.Context, assetID, userID string, data map[string]interface{}) error {
	return d.Dispatch(ctx, WebhookEvent{ID: fmt.Sprintf("asset-blocked-%s-%d", assetID, time.Now().UnixNano()), Type: "asset.blocked", AssetID: assetID, UserID: userID, Timestamp: time.Now().Unix(), Data: data})
}
