package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// fakeEngine is a minimal in-memory StorageEngine for proxy tests.
type fakeEngine struct {
	objects map[string]string
}

func (f *fakeEngine) Upload(ctx context.Context, key string, content io.Reader, metadata storage.ObjectMetadata) error {
	data, err := io.ReadAll(content)
	if err != nil {
		return err
	}
	f.objects[key] = string(data)
	return nil
}
func (f *fakeEngine) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	val, ok := f.objects[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return io.NopCloser(strings.NewReader(val)), nil
}
func (f *fakeEngine) Delete(ctx context.Context, key string) error {
	delete(f.objects, key)
	return nil
}
func (f *fakeEngine) GetPresignedURL(ctx context.Context, key string, expirySeconds int64) (string, error) {
	return "https://presigned.test/" + key, nil
}

// fakeResolver resolves engines by config id and exposes per-config CDN domains.
type fakeResolver struct {
	engines map[uuid.UUID]storage.StorageEngine
	cdns    map[uuid.UUID]string
}

func (r *fakeResolver) Engine(ctx context.Context, id uuid.UUID) (storage.StorageEngine, error) {
	if e, ok := r.engines[id]; ok {
		return e, nil
	}
	return nil, errors.New("engine not found")
}
func (r *fakeResolver) CDNDomain(ctx context.Context, id uuid.UUID) (string, error) {
	if c, ok := r.cdns[id]; ok {
		return c, nil
	}
	return "", nil
}

// Spec 08：StorageResolver 还要能报归属与"可用于外链"的 CDN，假实现按平台存储处理。
func (r *fakeResolver) OwnerType(context.Context, uuid.UUID) (string, error) {
	return "platform", nil
}

func (r *fakeResolver) ServedCDN(ctx context.Context, id uuid.UUID) (string, error) {
	return r.CDNDomain(ctx, id)
}

func newTestProxy(t *testing.T, asset *model.Asset) *MediaProxyHandler {
	t.Helper()
	objects := map[string]string{}
	if asset != nil {
		objects[asset.ObjectKey] = "LOCAL-CONTENT"
	}
	resolver := &fakeResolver{
		engines: map[uuid.UUID]storage.StorageEngine{
			uuid.MustParse("11111111-1111-1111-1111-111111111111"): &fakeEngine{objects: objects},
			uuid.MustParse("22222222-2222-2222-2222-222222222222"): &fakeEngine{objects: objects},
		},
		cdns: map[uuid.UUID]string{
			uuid.MustParse("22222222-2222-2222-2222-222222222222"): "img.test.com",
		},
	}
	return &MediaProxyHandler{
		resolver: resolver,
		lookup: func(ctx context.Context, objectKey string) (*model.Asset, error) {
			if asset != nil && asset.ObjectKey == objectKey {
				return asset, nil
			}
			return nil, errors.New("not found")
		},
	}
}

func TestMediaProxyStreamsAssetFromStorageRegardlessOfCDN(t *testing.T) {
	// 即使配置了 CDN 域名，/media/ 也不再 302（CDN 回源到本接口，跳转会死循环），
	// 而是始终从存储引擎流式返回。
	asset := &model.Asset{
		ID: uuid.New(), UserID: uuid.New(),
		StorageConfigID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ObjectKey:       "user/2026/08/06/img.png", OriginalName: "img.png", Status: "active", ModerationStatus: "approved",
	}
	handler := newTestProxy(t, asset)
	req := httptest.NewRequest(http.MethodGet, "/media/user/2026/08/06/img.png", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 stream, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "LOCAL-CONTENT" {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
}

func TestMediaProxyBlocksBlockedAsset(t *testing.T) {
	asset := &model.Asset{
		ID: uuid.New(), UserID: uuid.New(),
		StorageConfigID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ObjectKey:       "user/2026/08/06/img.png", OriginalName: "img.png", Status: "active",
	}
	handler := newTestProxy(t, asset)
	// 模拟 SHA256 去重：同一 object_key 存在 blocked 记录 → 物理文件整体拦截
	handler.canServe = func(_ context.Context, objectKey string) (bool, error) {
		return objectKey != asset.ObjectKey, nil
	}
	req := httptest.NewRequest(http.MethodGet, "/media/user/2026/08/06/img.png", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 forbidden, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMediaProxyThumbnailStreamsDerivedWebPWhenActive(t *testing.T) {
	asset := &model.Asset{
		ID: uuid.New(), UserID: uuid.New(),
		StorageConfigID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ObjectKey:       "user/2026/08/06/img.png", OriginalName: "img.png", Status: "active", ModerationStatus: "approved",
	}
	handler := newTestProxy(t, asset)
	req := httptest.NewRequest(http.MethodGet, "/media/user/2026/08/06/img.png?w=600", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	// active 时会先尝试派生变体，fake engine 中没有派生对象则回退原图流式返回
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 stream, got %d", rec.Code)
	}
}

func TestMediaProxyRejectsPendingModeration(t *testing.T) {
	asset := &model.Asset{
		ID: uuid.New(), UserID: uuid.New(),
		StorageConfigID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		ObjectKey:       "user/2026/08/06/img.png", OriginalName: "img.png", Status: "pending",
	}
	handler := newTestProxy(t, asset)
	req := httptest.NewRequest(http.MethodGet, "/media/user/2026/08/06/img.png?w=600", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestMediaProxyServesLocalAssetFromStorage(t *testing.T) {
	asset := &model.Asset{
		ID: uuid.New(), UserID: uuid.New(),
		StorageConfigID: uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		ObjectKey:       "user/2026/08/06/img.png", OriginalName: "img.png", Status: "active", ModerationStatus: "approved",
	}
	handler := newTestProxy(t, asset)
	req := httptest.NewRequest(http.MethodGet, "/media/user/2026/08/06/img.png", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "LOCAL-CONTENT" {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
}

func TestMediaProxyRejectsNonAsset(t *testing.T) {
	handler := newTestProxy(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/media/static.txt", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-asset, got %d", rec.Code)
	}
}
