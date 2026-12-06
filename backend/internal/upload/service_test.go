package upload

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/textproto"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

type testStore struct {
	existing  *model.Asset
	created   *model.Asset
	createErr error
}

func (s *testStore) FindBySHA256(context.Context, uuid.UUID, string) (*model.Asset, error) {
	if s.existing != nil {
		return s.existing, nil
	}
	return nil, errors.New("not found")
}
func (s *testStore) Create(_ context.Context, asset *model.Asset) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.created = asset
	return nil
}
func (s *testStore) Delete(context.Context, uuid.UUID) error { return nil }

type quotaTestStore struct {
	user *model.User
	used int64
}

func (s *quotaTestStore) GetUser(context.Context, uuid.UUID) (*model.User, error) { return s.user, nil }
func (s *quotaTestStore) UpdateUsage(_ context.Context, _ uuid.UUID, size int64) error {
	s.used += size
	return nil
}

type testEngine struct {
	uploaded  []string
	deleted   []string
	uploadErr error
}

func (e *testEngine) Upload(_ context.Context, key string, _ io.Reader, _ storage.ObjectMetadata) error {
	if e.uploadErr != nil {
		return e.uploadErr
	}
	e.uploaded = append(e.uploaded, key)
	return nil
}
func (e *testEngine) Download(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("unused")
}
func (e *testEngine) Delete(_ context.Context, key string) error {
	e.deleted = append(e.deleted, key)
	return nil
}
func (e *testEngine) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "", errors.New("unused")
}

type closeReader struct{ *strings.Reader }

func (closeReader) Close() error { return nil }

func newUploadService(t *testing.T, store *testStore, engine *testEngine) *Service {
	t.Helper()
	service, err := NewService(store, engine, Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestUploadCreatesPendingAsset(t *testing.T) {
	store, engine := &testStore{}, &testEngine{}
	service := newUploadService(t, store, engine)
	content := string(jpegMagicSample())
	result, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(content)}, &multipart.FileHeader{Filename: "photo.jpg", Size: int64(len(content)), Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Deduplicated || result.Asset.Status != "pending" || store.created == nil || len(engine.uploaded) != 1 {
		t.Fatalf("unexpected upload result: %+v", result)
	}
	if result.Asset.MD5 == "" || result.Asset.SHA256 == "" {
		t.Fatal("hashes were not calculated")
	}
}

func TestUploadDeduplicatesBySHA256(t *testing.T) {
	// 新去重设计：物理文件只存一份（复用 object key），但每次上传都新建独立 asset 记录。
	existing := &model.Asset{ID: uuid.New(), ObjectKey: "shared/object.jpg", Status: "pending"}
	store, engine := &testStore{existing: existing}, &testEngine{}
	service := newUploadService(t, store, engine)
	result, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(string(jpegMagicSample()))}, &multipart.FileHeader{Filename: "photo.jpg", Size: int64(len(jpegMagicSample())), Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if err != nil {
		t.Fatalf("upload err = %v", err)
	}
	if len(engine.uploaded) != 0 {
		t.Fatalf("deduplicated upload reached storage: %v", engine.uploaded)
	}
	if result.Asset.ObjectKey != existing.ObjectKey {
		t.Fatalf("object key not reused: got %q want %q", result.Asset.ObjectKey, existing.ObjectKey)
	}
	if result.Asset.ID == existing.ID {
		t.Fatal("dedup must create a new asset record")
	}
}

func TestUploadDedupBindsExistingStorageNode(t *testing.T) {
	// 去重命中：对象物理存在于 existing 的存储节点，新 asset 必须绑定该节点，
	// 否则按默认存储（如 OSS）路由会指向不存在的对象，生成的链接 404。
	existingNode := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	existing := &model.Asset{ID: uuid.New(), ObjectKey: "shared/object.jpg", Status: "pending", StorageConfigID: existingNode}
	store, engine := &testStore{existing: existing}, &testEngine{}
	service, err := NewService(store, engine, Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(string(jpegMagicSample()))}, &multipart.FileHeader{Filename: "photo.jpg", Size: int64(len(jpegMagicSample())), Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Asset.StorageConfigID != existingNode {
		t.Fatalf("dedup asset must bind existing storage node: got %s want %s", result.Asset.StorageConfigID, existingNode)
	}
	if len(engine.uploaded) != 0 {
		t.Fatalf("deduplicated upload reached storage: %v", engine.uploaded)
	}
}

func TestUploadCleansObjectWhenDatabaseWriteFails(t *testing.T) {
	store, engine := &testStore{createErr: errors.New("database unavailable")}, &testEngine{}
	service := newUploadService(t, store, engine)
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(string([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2'}))}, &multipart.FileHeader{Filename: "clip.mp4", Size: 12, Header: textproto.MIMEHeader{"Content-Type": []string{"video/mp4"}}})
	if err == nil || len(engine.uploaded) != 1 || len(engine.deleted) != 1 || engine.deleted[0] != engine.uploaded[0] {
		t.Fatalf("cleanup failed: err=%v uploaded=%v deleted=%v", err, engine.uploaded, engine.deleted)
	}
}

func TestUploadRejectsTooLargeAndUnsupported(t *testing.T) {
	store, engine := &testStore{}, &testEngine{}
	service := newUploadService(t, store, engine)
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(strings.Repeat("x", 10))}, &multipart.FileHeader{Filename: "big.jpg", Size: 2000, Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("large file error = %v", err)
	}
	_, err = service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader("text")}, &multipart.FileHeader{Filename: "file.txt", Size: 4, Header: textproto.MIMEHeader{"Content-Type": []string{"text/plain"}}})
	if !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("unsupported error = %v", err)
	}
}
