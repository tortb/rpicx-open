package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestWebhookConfigServiceEncryptsSecretAndHidesIt(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE webhook_configs (id BLOB PRIMARY KEY, name TEXT NOT NULL, url TEXT NOT NULL, secret JSON NOT NULL, events JSON NOT NULL, enabled BOOLEAN NOT NULL, created_at DATETIME, updated_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	encrypter, err := security.NewEncrypter([]byte(strings.Repeat("w", 32)))
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewWebhookConfigService(db, encrypter)
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.Save(context.Background(), uuid.Nil, WebhookConfigInput{Name: "test", URL: "https://example.com/hook", Secret: "super-secret", Events: []string{"asset.uploaded"}, Enabled: true})
	if err != nil || view.Name != "test" {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	var raw model.WebhookConfig
	if err := db.First(&raw, view.ID).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw.Secret), "super-secret") {
		t.Fatal("secret stored in plaintext")
	}
	listed, err := service.List(context.Background())
	if err != nil || len(listed) != 1 {
		t.Fatalf("listed=%v err=%v", listed, err)
	}
}
