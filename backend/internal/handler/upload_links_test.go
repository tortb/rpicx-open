package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/upload"
)

type linkUploadStore struct{ asset *model.Asset }

func (s *linkUploadStore) FindBySHA256(context.Context, uuid.UUID, string) (*model.Asset, error) {
	return nil, io.EOF
}
func (s *linkUploadStore) Create(_ context.Context, asset *model.Asset) error {
	s.asset = asset
	return nil
}
func (s *linkUploadStore) Delete(context.Context, uuid.UUID) error { return nil }

type linkUploadEngine struct{}

func (linkUploadEngine) Upload(context.Context, string, io.Reader, storage.ObjectMetadata) error {
	return nil
}
func (linkUploadEngine) Download(context.Context, string) (io.ReadCloser, error) { return nil, io.EOF }
func (linkUploadEngine) Delete(context.Context, string) error                    { return nil }
func (linkUploadEngine) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "https://cdn.example.test/object.jpg", nil
}
func TestUploadHandlerReturnsLinkFormats(t *testing.T) {
	store := &linkUploadStore{}
	service, err := upload.NewService(store, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewUploadHandler(service, linkUploadEngine{}, "")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="files"; filename="object.jpg"`}, "Content-Type": {"image/jpeg"}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'})
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request = request.WithContext(context.WithValue(request.Context(), middleware.UserIDContextKey, uuid.New()))
	recorder := httptest.NewRecorder()
	handler.Upload(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Items []struct {
			Links struct{ URL, Markdown, HTML, BBCode string } `json:"links"`
		} `json:"items"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Links.URL == "" || payload.Items[0].Links.Markdown == "" || payload.Items[0].Links.HTML == "" || payload.Items[0].Links.BBCode == "" {
		t.Fatalf("payload=%+v", payload)
	}
}

func TestUploadHandlerEnqueuesProcessing(t *testing.T) {
	store := &linkUploadStore{}
	service, err := upload.NewService(store, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	var enqueued []string
	h := NewUploadHandler(service, linkUploadEngine{}, "")
	h.SetAssetEnqueuer(func(_ context.Context, assetID, userID, mediaType string) error {
		enqueued = append(enqueued, assetID+"|"+userID+"|"+mediaType)
		return nil
	})
	userID := uuid.New()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="files"; filename="object.jpg"`}, "Content-Type": {"image/jpeg"}})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'})
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request = request.WithContext(context.WithValue(request.Context(), middleware.UserIDContextKey, userID))
	recorder := httptest.NewRecorder()
	h.Upload(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if len(enqueued) != 1 {
		t.Fatalf("expected exactly one enqueue call, got %d (%v)", len(enqueued), enqueued)
	}
	want := store.asset.ID.String() + "|" + userID.String() + "|image"
	if enqueued[0] != want {
		t.Fatalf("enqueue=%q want=%q", enqueued[0], want)
	}
}

func TestUploadHandlerSkipsEnqueueOnFailure(t *testing.T) {
	store := &linkUploadStore{}
	service, err := upload.NewService(store, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	h := NewUploadHandler(service, linkUploadEngine{}, "")
	h.SetAssetEnqueuer(func(context.Context, string, string, string) error {
		calls++
		return nil
	})
	h.service = nil // force failure path so nothing is enqueued
	request := httptest.NewRequest(http.MethodPost, "/api/v1/upload", bytes.NewReader(nil))
	request = request.WithContext(context.WithValue(request.Context(), middleware.UserIDContextKey, uuid.New()))
	recorder := httptest.NewRecorder()
	h.Upload(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", recorder.Code)
	}
	if calls != 0 {
		t.Fatalf("enqueuer should not be called on failure, got %d calls", calls)
	}
}
