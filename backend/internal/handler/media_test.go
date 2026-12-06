package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

type mediaEngine struct {
	objects map[string][]byte
	err     error
}

func (e *mediaEngine) Upload(context.Context, string, io.Reader, storage.ObjectMetadata) error {
	return nil
}
func (e *mediaEngine) Download(_ context.Context, key string) (io.ReadCloser, error) {
	if e.err != nil {
		return nil, e.err
	}
	data, ok := e.objects[key]
	if !ok {
		return nil, io.EOF
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}
func (e *mediaEngine) Delete(context.Context, string) error { return nil }
func (e *mediaEngine) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "", nil
}

type mediaResolver struct {
	engine storage.StorageEngine
	cdn    string
}

func (r mediaResolver) Engine(context.Context, uuid.UUID) (storage.StorageEngine, error) {
	return r.engine, nil
}
func (r mediaResolver) CDNDomain(context.Context, uuid.UUID) (string, error) {
	return r.cdn, nil
}

func (r mediaResolver) OwnerType(context.Context, uuid.UUID) (string, error) {
	return "platform", nil
}

func (r mediaResolver) ServedCDN(ctx context.Context, id uuid.UUID) (string, error) {
	return r.CDNDomain(ctx, id)
}

func newTestMediaHandler(engine storage.StorageEngine, allow bool, objectKey string) *MediaHandler {
	return &MediaHandler{
		resolver: mediaResolver{engine: engine},
		lookup: func(context.Context, uuid.UUID, uuid.UUID) (*model.Asset, error) {
			if !allow {
				return nil, errors.New("not found")
			}
			return &model.Asset{StorageConfigID: uuid.New(), ModerationStatus: "approved", ObjectKey: objectKey}, nil
		},
	}
}

func requestMedia(t *testing.T, h *MediaHandler, path, userID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDContextKey, uuid.MustParse(userID)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// S-43 回归：URL 只承载资产 ID，取字节必须用资产库中的 object_key（与封禁/审核
// 判定同口径）。生产对象键是 "user/日期/uuid.ext" 形态，绝不存在 "{uuid}" 这样的键——
// 旧实现按 URL 串取字节时本用例即失败（读取键不存在 → 404）。
func TestMediaHandlerServesOwnedObject(t *testing.T) {
	assetID := uuid.New().String()
	objectKey := "user/2026/09/24/real-object-name.jpg"
	engine := &mediaEngine{objects: map[string][]byte{objectKey: {0x1, 0x2, 0x3}}}
	h := newTestMediaHandler(engine, true, objectKey)
	rec := requestMedia(t, h, "/api/v1/media/"+assetID, uuid.New().String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("content-type=%q", got)
	}
	if rec.Body.Len() != 3 {
		t.Fatalf("body=%v", rec.Body.Bytes())
	}
}

func TestMediaHandlerRejectsForeignObject(t *testing.T) {
	assetID := uuid.New().String()
	h := newTestMediaHandler(&mediaEngine{objects: map[string][]byte{"user/x.jpg": {1}}}, false, "user/x.jpg")
	rec := requestMedia(t, h, "/api/v1/media/"+assetID, uuid.New().String())
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d want 404", rec.Code)
	}
}

func TestMediaHandlerRejectsPendingModeration(t *testing.T) {
	assetID := uuid.New().String()
	h := newTestMediaHandler(&mediaEngine{objects: map[string][]byte{"user/x.jpg": {1}}}, true, "user/x.jpg")
	h.lookup = func(context.Context, uuid.UUID, uuid.UUID) (*model.Asset, error) {
		return &model.Asset{StorageConfigID: uuid.New(), ModerationStatus: "pending-review"}, nil
	}
	rec := requestMedia(t, h, "/api/v1/media/"+assetID, uuid.New().String())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", rec.Code)
	}
}

func TestMediaHandlerUsesDerivedVariantForWidth(t *testing.T) {
	assetID := uuid.New().String()
	objectKey := "user/2026/09/24/pic.jpg"
	engine := &mediaEngine{
		objects: map[string][]byte{
			objectKey:                         {1, 2, 3},
			objectKey + ".derived/image.webp": {4, 5},
			objectKey + ".derived/thumb.jpg":  {6, 7},
		},
	}
	h := newTestMediaHandler(engine, true, objectKey)
	rec := requestMedia(t, h, "/api/v1/media/"+assetID+"?w=600", uuid.New().String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/webp" {
		t.Fatalf("content-type=%q want image/webp", got)
	}
	if rec.Body.Len() != 2 {
		t.Fatalf("body=%v", rec.Body.Bytes())
	}
}

func TestMediaHandlerFallsBackWhenDerivedMissing(t *testing.T) {
	assetID := uuid.New().String()
	objectKey := "user/2026/09/24/pic.jpg"
	engine := &mediaEngine{objects: map[string][]byte{objectKey: {9}}}
	h := newTestMediaHandler(engine, true, objectKey)
	rec := requestMedia(t, h, "/api/v1/media/"+assetID+"?w=600", uuid.New().String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if rec.Body.Len() != 1 {
		t.Fatalf("body=%v", rec.Body.Bytes())
	}
}

// 显式派生 URL（{assetID}.derived/image.webp）也必须落到 object_key + ".derived/..."
// 的真实对象上，而不是 "{assetID}.derived/..."。
func TestMediaHandlerExplicitDerivedSuffixUsesObjectKey(t *testing.T) {
	assetID := uuid.New().String()
	objectKey := "user/2026/09/24/pic.jpg"
	engine := &mediaEngine{objects: map[string][]byte{objectKey + ".derived/image.webp": {4, 5}}}
	h := newTestMediaHandler(engine, true, objectKey)
	rec := requestMedia(t, h, "/api/v1/media/"+assetID+".derived/image.webp", uuid.New().String())
	if rec.Code != http.StatusOK || rec.Body.Len() != 2 {
		t.Fatalf("status=%d body=%v", rec.Code, rec.Body.Bytes())
	}
}

// CDN 302 的目标同样必须是 object_key（旧实现跳 {uuid}，CDN 上并不存在该对象）。
func TestMediaHandlerCDNRedirectUsesObjectKey(t *testing.T) {
	assetID := uuid.New().String()
	objectKey := "user/2026/09/24/pic.jpg"
	h := &MediaHandler{
		resolver: mediaResolver{engine: &mediaEngine{objects: map[string][]byte{}}, cdn: "cdn.example.com/"},
		lookup: func(context.Context, uuid.UUID, uuid.UUID) (*model.Asset, error) {
			return &model.Asset{StorageConfigID: uuid.New(), ModerationStatus: "approved", ObjectKey: objectKey}, nil
		},
	}
	rec := requestMedia(t, h, "/api/v1/media/"+assetID, uuid.New().String())
	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://cdn.example.com/"+objectKey {
		t.Fatalf("location=%q", loc)
	}
}

// TestMediaHandlerBlocksWhenSiblingAssetBlocked 覆盖问题 6：同一 object_key（SHA256 去重
// 共享物理文件）下存在 blocked 资产时，/api/v1/media 必须与 /media/ 一样整体拦截。
func TestMediaHandlerBlocksWhenSiblingAssetBlocked(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// 显式建表：模型默认值含 Postgres 的 gen_random_uuid()，AutoMigrate 在 sqlite
	// 上会生成非法 DDL（参照 projects_test.go 的做法）。
	const assetsDDL = `CREATE TABLE assets (
		id BLOB PRIMARY KEY,
		user_id BLOB NOT NULL,
		storage_config_id BLOB NOT NULL,
		object_key TEXT NOT NULL,
		original_name TEXT NOT NULL DEFAULT '',
		media_type TEXT NOT NULL DEFAULT '',
		mime_type TEXT NOT NULL DEFAULT '',
		size_bytes INTEGER NOT NULL DEFAULT 0,
		md5 TEXT NOT NULL DEFAULT '',
		sha256 TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		moderation_status TEXT NOT NULL DEFAULT 'pending-review',
		client_batch_id TEXT,
		content_identifier TEXT,
		shot_at DATETIME,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME
	)`
	if err := db.Exec(assetsDDL).Error; err != nil {
		t.Fatalf("ddl: %v", err)
	}
	owner := uuid.New()
	sharedKey := "user/2026/09/24/shared.jpg"
	own := model.Asset{ID: uuid.New(), UserID: owner, ObjectKey: sharedKey, Status: "active", ModerationStatus: "approved", StorageConfigID: uuid.New()}
	twin := model.Asset{ID: uuid.New(), UserID: uuid.New(), ObjectKey: sharedKey, Status: "active", ModerationStatus: "blocked", StorageConfigID: uuid.New()}
	if err := db.Create(&own).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&twin).Error; err != nil {
		t.Fatal(err)
	}
	h, err := NewMediaHandler(db, mediaResolver{engine: &mediaEngine{objects: map[string][]byte{sharedKey: {1}}}})
	if err != nil {
		t.Fatal(err)
	}
	rec := requestMedia(t, h, "/api/v1/media/"+own.ID.String(), owner.String())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want 403", rec.Code)
	}
}
