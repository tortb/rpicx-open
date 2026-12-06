package events

import (
	"context"
	"testing"
	"time"
)

func TestAssetBusPublishesAndUnsubscribes(t *testing.T) {
	bus := NewAssetBus()
	ctx, cancel := context.WithCancel(context.Background())
	subscriber := bus.Subscribe(ctx)
	bus.Publish(AssetUpdated{AssetID: "asset-1", Status: "active"})
	select {
	case event := <-subscriber:
		if event.AssetID != "asset-1" || event.Status != "active" {
			t.Fatalf("event=%+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("event not received")
	}
	cancel()
	time.Sleep(10 * time.Millisecond)
	bus.Publish(AssetUpdated{AssetID: "asset-2", Status: "active"})
}
