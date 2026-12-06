package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

type livePhotoStore struct {
	assets  []model.Asset
	created *model.Asset
	parts   []model.LivePhotoPart
}

func (s *livePhotoStore) FindBatchParts(context.Context, uuid.UUID, string) ([]model.Asset, error) {
	return s.assets, nil
}
func (s *livePhotoStore) CreateAsset(_ context.Context, asset *model.Asset) error {
	s.created = asset
	return nil
}
func (s *livePhotoStore) CreateParts(_ context.Context, parts []model.LivePhotoPart) error {
	s.parts = parts
	return nil
}
func TestAppleLivePhotoPair(t *testing.T) {
	user := uuid.New()
	store := &livePhotoStore{assets: []model.Asset{{ID: uuid.New(), UserID: user, MediaType: "image", SizeBytes: 10, ContentIdentifier: "cid-1"}, {ID: uuid.New(), UserID: user, MediaType: "video", SizeBytes: 20, ContentIdentifier: "cid-1"}}}
	service, err := NewAppleLivePhotoService(store)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := service.Pair(context.Background(), user, "batch")
	if err != nil || asset.MediaType != "live_photo" || len(store.parts) != 2 {
		t.Fatalf("asset=%+v parts=%d err=%v", asset, len(store.parts), err)
	}
}
func TestAppleLivePhotoRejectsMismatchedIdentifiers(t *testing.T) {
	user := uuid.New()
	store := &livePhotoStore{assets: []model.Asset{{ID: uuid.New(), UserID: user, MediaType: "image", ContentIdentifier: "cid-1"}, {ID: uuid.New(), UserID: user, MediaType: "video", ContentIdentifier: "cid-2"}}}
	service, err := NewAppleLivePhotoService(store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Pair(context.Background(), user, "batch"); !errors.Is(err, ErrLivePhotoPairNotFound) {
		t.Fatalf("error = %v", err)
	}
}
func TestExtractContentIdentifier(t *testing.T) {
	got, err := ExtractContentIdentifier(strings.NewReader("xxcom.apple.quicktime.content.identifier=abc-123\x00yy"))
	if err != nil || got != "abc-123" {
		t.Fatalf("got=%q err=%v", got, err)
	}
	_, err = ExtractContentIdentifier(strings.NewReader("none"))
	if err == nil {
		t.Fatal("expected missing identifier")
	}
}
