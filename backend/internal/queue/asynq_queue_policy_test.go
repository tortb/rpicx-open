package queue

import (
	"context"
	"testing"
)

func TestVideoReviewQueueDefaultsAreIsolated(t *testing.T) {
	client, err := NewClient(Config{RedisAddr: "localhost:6379", QueueName: "default"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if client.videoReviewQueue != "default-video-review" || client.videoReviewQueue == client.queue {
		t.Fatalf("queues=%q/%q", client.queue, client.videoReviewQueue)
	}
	_ = context.Background()
}
