package worker

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

func TestGORMMediaMetadataStorePostgres(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	userID, storageID, assetID := uuid.New(), uuid.New(), uuid.New()
	user := model.User{ID: userID, Email: "worker-" + assetID.String() + "@example.test", PasswordHash: "test"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	storage := model.StorageConfig{ID: storageID, Name: "worker-test-" + assetID.String(), Driver: "local", Endpoint: "/tmp", Bucket: "local", Enabled: true}
	if err := db.Create(&storage).Error; err != nil {
		t.Fatal(err)
	}
	asset := model.Asset{ID: assetID, UserID: userID, StorageConfigID: storageID, ObjectKey: "worker/" + assetID.String(), OriginalName: "sample.jpg", MediaType: "image", MIMEType: "image/jpeg", SizeBytes: 1, MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64), Status: "pending"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	store := NewGORMMediaMetadataStore(db)
	metadata := &model.MediaMetadata{AssetID: assetID, Width: 32, Height: 24, Blurhash: "test-blurhash"}
	if err := store.Save(context.Background(), metadata); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkAssetActive(context.Background(), assetID.String()); err != nil {
		t.Fatal(err)
	}
	var found model.MediaMetadata
	if err := db.First(&found, "asset_id = ?", assetID).Error; err != nil {
		t.Fatal(err)
	}
	if found.Width != 32 || found.Height != 24 {
		t.Fatalf("metadata=%+v", found)
	}
	if err := db.Delete(&model.Asset{}, "id = ?", assetID).Error; err != nil {
		t.Fatal(err)
	}
	_ = db.Delete(&model.StorageConfig{}, "id = ?", storageID)
	_ = db.Delete(&model.User{}, userID)
}
