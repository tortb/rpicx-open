package project

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
)

type testConfigLoader struct{ cfg model.StorageConfig }

func (l testConfigLoader) LoadStorageConfig(context.Context, uuid.UUID) (model.StorageConfig, error) {
	return l.cfg, nil
}
func (l testConfigLoader) DefaultStorageConfig(context.Context) (model.StorageConfig, error) {
	return l.cfg, nil
}

func newTestService(t *testing.T) (*Service, *gorm.DB, uuid.UUID, uuid.UUID) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE projects (id BLOB PRIMARY KEY, name TEXT NOT NULL, slug TEXT NOT NULL UNIQUE, description TEXT NOT NULL DEFAULT '', created_by BLOB NOT NULL, status TEXT NOT NULL DEFAULT 'active', created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE project_members (project_id BLOB NOT NULL, user_id BLOB NOT NULL, role TEXT NOT NULL DEFAULT 'viewer', created_at DATETIME, PRIMARY KEY (project_id, user_id))`,
		`CREATE TABLE project_api_keys (id BLOB PRIMARY KEY, project_id BLOB NOT NULL, user_id BLOB NOT NULL, name TEXT NOT NULL, key_hash TEXT NOT NULL UNIQUE, key_prefix TEXT NOT NULL, scopes TEXT NOT NULL DEFAULT '[]', last_used_at DATETIME, revoked_at DATETIME, expires_at DATETIME, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE upload_sessions (id BLOB PRIMARY KEY, project_id BLOB NOT NULL, storage_config_id BLOB NOT NULL, user_id BLOB NOT NULL, object_key TEXT NOT NULL, filename TEXT NOT NULL DEFAULT '', content_type TEXT NOT NULL DEFAULT '', size_bytes INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending', moderation_status TEXT NOT NULL DEFAULT 'pending-review', moderation_reason TEXT NOT NULL DEFAULT '', uploaded_at DATETIME, expires_at DATETIME NOT NULL, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE project_logs (id BLOB PRIMARY KEY, project_id BLOB NOT NULL, user_id BLOB, action TEXT NOT NULL, resource TEXT NOT NULL DEFAULT '', resource_id BLOB, ip_address TEXT NOT NULL DEFAULT '0.0.0.0', user_agent TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT 'success', error TEXT NOT NULL DEFAULT '', created_at DATETIME)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	enc, err := security.NewEncrypter(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	factory, err := storage.NewFactory(enc)
	if err != nil {
		t.Fatal(err)
	}
	cfg := model.StorageConfig{ID: uuid.New(), Name: "test", Driver: "local", Endpoint: t.TempDir(), Bucket: "local", Credentials: []byte(`{}`), Enabled: true, IsDefault: true}
	router, err := storage.NewRouter(factory, testConfigLoader{cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(db, router)
	if err != nil {
		t.Fatal(err)
	}
	owner := uuid.New()
	project, err := svc.CreateProject(context.Background(), owner, "Test Project", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return svc, db, owner, project.ID
}
