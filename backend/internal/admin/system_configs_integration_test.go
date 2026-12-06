package admin

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

func TestSystemConfigRedisCacheIntegration(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	redisAddr := strings.TrimSpace(os.Getenv("TEST_REDIS_ADDR"))
	if databaseURL == "" || redisAddr == "" {
		t.Skip("TEST_DATABASE_URL or TEST_REDIS_ADDR is not set")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: redisAddr, Password: os.Getenv("TEST_REDIS_PASSWORD")})
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	service, err := NewSystemConfigService(db, client)
	if err != nil {
		t.Fatal(err)
	}
	key := "site.name.integration"
	if err := service.Set(ctx, key, "Rpicx Integration"); err != nil {
		t.Fatal(err)
	}
	value, err := service.Get(ctx, key)
	if err != nil || value != "Rpicx Integration" {
		t.Fatalf("value=%q err=%v", value, err)
	}
	if err := client.Set(ctx, service.key(key), "Cached Value", 0).Err(); err != nil {
		t.Fatal(err)
	}
	value, err = service.Get(ctx, key)
	if err != nil || value != "Rpicx Integration" {
		t.Fatalf("local value=%q err=%v", value, err)
	}
	service.mu.Lock()
	delete(service.local, key)
	service.mu.Unlock()
	value, err = service.Get(ctx, key)
	if err != nil || value != "Cached Value" {
		t.Fatalf("redis value=%q err=%v", value, err)
	}
	if err := service.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	var config model.SystemConfig
	if err := db.First(&config, "key = ?", key).Error; err == nil {
		t.Fatal("config was not deleted")
	}
	_ = client.Close()
}
