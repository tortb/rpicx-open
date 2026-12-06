package queue

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestRedisConsumesTask(t *testing.T) {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		t.Skip("REDIS_ADDR not configured")
	}
	password := os.Getenv("REDIS_PASSWORD")
	queueName := "rpicx-test-" + time.Now().Format("150405")
	client, err := NewClient(Config{RedisAddr: addr, RedisPassword: password, QueueName: queueName})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var consumed atomic.Bool
	server := asynq.NewServer(asynq.RedisClientOpt{Addr: addr, Password: password}, asynq.Config{Concurrency: 1, Queues: map[string]int{queueName: 1}})
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskImageProcess, func(_ context.Context, task *asynq.Task) error {
		_, err := DecodeAssetPayload(task)
		consumed.Store(err == nil)
		return err
	})
	if err := server.Start(mux); err != nil {
		t.Fatal(err)
	}
	defer server.Shutdown()
	if _, err := client.EnqueueAsset(context.Background(), TaskImageProcess, AssetPayload{AssetID: "asset", UserID: "user"}, 0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !consumed.Load() && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if !consumed.Load() {
		t.Fatal("task was not consumed")
	}
}
