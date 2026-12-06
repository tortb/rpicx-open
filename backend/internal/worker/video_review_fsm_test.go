package worker

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
)

type reviewMemoryStorage struct{ data []byte }

func (s reviewMemoryStorage) Upload(context.Context, string, io.Reader, storage.ObjectMetadata) error {
	return nil
}
func (s reviewMemoryStorage) Download(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}
func (s reviewMemoryStorage) Delete(context.Context, string) error { return nil }
func (s reviewMemoryStorage) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "", nil
}

type reviewLookup struct{}

func (reviewLookup) ObjectKeyAndMIME(context.Context, string) (string, string, error) {
	return "video.mp4", "video/mp4", nil
}

type pendingFSMStore struct{ audit *model.ModerationAudit }

func (s *pendingFSMStore) GetStatus(context.Context, uuid.UUID) (string, error) {
	return service.ModerationPending, nil
}
func (s *pendingFSMStore) SetStatus(context.Context, uuid.UUID, string) error { return nil }
func (s *pendingFSMStore) AddAudit(_ context.Context, audit *model.ModerationAudit) error {
	s.audit = audit
	return nil
}

type reviewFrameExtractor struct{}

func (reviewFrameExtractor) Extract(context.Context, io.Reader, int) ([][]byte, error) {
	return [][]byte{[]byte("frame")}, nil
}

type reviewProvider struct{}

func (reviewProvider) Name() string { return "test" }
func (reviewProvider) Classify(context.Context, io.Reader, string) (moderation.Result, error) {
	return moderation.Result{Decision: moderation.DecisionApproved, Provider: "test"}, nil
}

type reviewOCR struct{}

func (reviewOCR) ExtractText([]byte) (string, error) { return "secret", nil }
func TestVideoReviewOCRTransitionsToPendingReview(t *testing.T) {
	store := &pendingFSMStore{}
	fsm, err := service.NewModerationFSM(store)
	if err != nil {
		t.Fatal(err)
	}
	frameModerator, err := moderation.NewFrameModerator(reviewFrameExtractor{}, reviewProvider{})
	if err != nil {
		t.Fatal(err)
	}
	// reviewProvider 不实现 VideoURLClassifier，所以 SupportsVideoURL() 返回 false，
	// worker 会走本地截帧审核路径。
	moderationSvc, err := moderation.NewService([]moderation.Provider{reviewProvider{}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	reviewer, err := NewVideoReviewWorker(reviewMemoryStorage{data: []byte("video")}, moderationSvc, frameModerator, reviewLookup{}, fsm, reviewOCR{}, moderation.NewSensitiveMatcher([]string{"secret"}), 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := reviewer.Process(context.Background(), queue.AssetPayload{AssetID: "11111111-1111-1111-1111-111111111111"}); err != nil {
		t.Fatal(err)
	}
	if store.audit == nil || store.audit.ToStatus != service.ModerationPending {
		t.Fatalf("audit=%+v", store.audit)
	}
}
