package events

import (
	"context"
	"encoding/json"

	"github.com/redis/go-redis/v9"
)

// AssetUpdatedChannel is the Redis Pub/Sub channel used to relay asset status
// changes from the worker process to the API process, which fans them out to
// SSE clients. Workers and the API may run in separate processes, so the
// in-process AssetBus alone cannot deliver events across the boundary.
const AssetUpdatedChannel = "rpicx:events:asset-updated"

// PublishAssetUpdated publishes an asset status change to Redis. It is called
// by workers after a media-processing/moderation step completes.
func PublishAssetUpdated(ctx context.Context, client *redis.Client, event AssetUpdated) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return client.Publish(ctx, AssetUpdatedChannel, data).Err()
}

// BridgeAssetUpdated relays Redis asset-updated messages into the local
// in-process bus. It blocks until ctx is done; run it in a goroutine on the
// API side, typically for the lifetime of the process.
func BridgeAssetUpdated(ctx context.Context, client *redis.Client, bus *AssetBus) {
	sub := client.Subscribe(ctx, AssetUpdatedChannel)
	defer func() { _ = sub.Close() }()
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var event AssetUpdated
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				continue
			}
			bus.Publish(event)
		}
	}
}
