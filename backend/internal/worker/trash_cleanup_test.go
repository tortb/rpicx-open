package worker

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// TestTrashCleanupWorkerDeletesObjectsAndRows verifies that expired
// soft-deleted assets are hard-deleted from the DB and their storage objects
// (original + derived) are removed. Runs against a real PostgreSQL via
// TEST_DATABASE_URL (CI), skipped locally otherwise.
func TestTrashCleanupWorkerDeletesObjectsAndRows(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("", "rpicx-trash-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	userID, storageID, assetID := uuid.New(), uuid.New(), uuid.New()
	user := model.User{ID: userID, Email: "trash-" + assetID.String() + "@example.test", PasswordHash: "test"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	storageCfg := model.StorageConfig{ID: storageID, Name: "trash-test-" + assetID.String(), Driver: "local", Endpoint: root, Bucket: "local", Enabled: true}
	if err := db.Create(&storageCfg).Error; err != nil {
		t.Fatal(err)
	}
	engine, err := storage.NewLocalStorage(root, "")
	if err != nil {
		t.Fatal(err)
	}
	objectKey := "trash/" + assetID.String() + ".jpg"
	if err := engine.Upload(context.Background(), objectKey, bytes.NewReader([]byte("original")), storage.ObjectMetadata{ContentType: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	if err := engine.Upload(context.Background(), objectKey+".derived/thumb.jpg", bytes.NewReader([]byte("thumb")), storage.ObjectMetadata{ContentType: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	asset := model.Asset{ID: assetID, UserID: userID, StorageConfigID: storageID, ObjectKey: objectKey, OriginalName: "x.jpg", MediaType: "image", MIMEType: "image/jpeg", SizeBytes: 8, MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64), Status: "active"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Asset{}).Where("id = ?", assetID).Update("deleted_at", old).Error; err != nil {
		t.Fatal(err)
	}

	w, err := NewTrashCleanupWorker(db, storageResolverFn{engine: engine})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	var count int64
	if err := db.Unscoped().Model(&model.Asset{}).Where("id = ?", assetID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("asset row still present: %d", count)
	}
	if _, err := os.Stat(root + "/" + objectKey); !os.IsNotExist(err) {
		t.Fatalf("original object still exists: %v", err)
	}
	if _, err := os.Stat(root + "/" + objectKey + ".derived/thumb.jpg"); !os.IsNotExist(err) {
		t.Fatalf("derived object still exists: %v", err)
	}
}

type storageResolverFn struct{ engine storage.StorageEngine }

func (r storageResolverFn) Engine(context.Context, uuid.UUID) (storage.StorageEngine, error) {
	return r.engine, nil
}
