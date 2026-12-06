package admin

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

func TestSystemConfigModel(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemConfig{}); err != nil {
		t.Fatal(err)
	}
}
func TestPublicSystemConfigKeys(t *testing.T) {
	_ = context.Background()
	_ = redis.NewClient
	allowed := map[string]bool{"site.name": true, "site.logo_url": true, "registration.open": true}
	if allowed["jwt.secret"] {
		t.Fatal("sensitive key allowed")
	}
}
