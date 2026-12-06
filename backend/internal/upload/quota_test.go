package upload

import (
	"context"
	"errors"
	"mime/multipart"
	"net/textproto"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

func TestUploadRejectsStorageQuotaExceeded(t *testing.T) {
	store, engine := &testStore{}, &testEngine{}
	quota := &quotaTestStore{user: &model.User{StorageQuotaBytes: 10, StorageUsedBytes: 8}}
	service, err := NewService(store, engine, Config{MaxFileSize: 1024, StorageConfigID: uuid.New(), Quota: quota})
	if err != nil {
		t.Fatal(err)
	}
	content := string(jpegMagicSample())
	_, err = service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(content)}, &multipart.FileHeader{Filename: "photo.jpg", Size: int64(len(content)), Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("err=%v", err)
	}
	if len(engine.uploaded) != 0 {
		t.Fatal("quota-rejected upload reached storage")
	}
}
