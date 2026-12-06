package service

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

var ErrLivePhotoPairNotFound = errors.New("live photo pair not found")

type LivePhotoStore interface {
	FindBatchParts(ctx context.Context, userID uuid.UUID, batchID string) ([]model.Asset, error)
	CreateAsset(ctx context.Context, asset *model.Asset) error
	CreateParts(ctx context.Context, parts []model.LivePhotoPart) error
}

type AppleLivePhotoService struct{ store LivePhotoStore }

func NewAppleLivePhotoService(store LivePhotoStore) (*AppleLivePhotoService, error) {
	if store == nil {
		return nil, errors.New("live photo store is required")
	}
	return &AppleLivePhotoService{store: store}, nil
}

func (s *AppleLivePhotoService) Pair(ctx context.Context, userID uuid.UUID, batchID string) (*model.Asset, error) {
	if userID == uuid.Nil || strings.TrimSpace(batchID) == "" {
		return nil, ErrLivePhotoPairNotFound
	}
	assets, err := s.store.FindBatchParts(ctx, userID, batchID)
	if err != nil {
		return nil, err
	}
	var photo, motion *model.Asset
	for i := range assets {
		switch assets[i].MediaType {
		case "image":
			photo = &assets[i]
		case "video":
			motion = &assets[i]
		}
	}
	if photo == nil || motion == nil {
		return nil, ErrLivePhotoPairNotFound
	}
	// 有 ContentIdentifier 时严格匹配，为空时按同批次 media type 宽松配对
	if photo.ContentIdentifier != "" && motion.ContentIdentifier != "" && photo.ContentIdentifier != motion.ContentIdentifier {
		return nil, ErrLivePhotoPairNotFound
	}
	live := &model.Asset{ID: uuid.New(), UserID: userID, StorageConfigID: photo.StorageConfigID, OriginalName: photo.OriginalName, MediaType: "live_photo", MIMEType: "application/live-photo", SizeBytes: photo.SizeBytes + motion.SizeBytes, MD5: photo.MD5, SHA256: photo.SHA256, Status: photo.Status, ClientBatchID: batchID}
	if err := s.store.CreateAsset(ctx, live); err != nil {
		return nil, err
	}
	parts := []model.LivePhotoPart{{LiveAssetID: live.ID, AssetID: photo.ID, Role: "photo"}, {LiveAssetID: live.ID, AssetID: motion.ID, Role: "motion"}}
	if err := s.store.CreateParts(ctx, parts); err != nil {
		return nil, err
	}
	return live, nil
}

func ExtractContentIdentifier(reader io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(reader, 64<<20))
	if err != nil {
		return "", err
	}
	for _, marker := range [][]byte{[]byte("com.apple.quicktime.content.identifier"), []byte("com.apple.quicktime.content.identifier\x00")} {
		if index := bytesIndex(data, marker); index >= 0 {
			start := index + len(marker)
			for start < len(data) && (data[start] == 0 || data[start] == ':' || data[start] == '=') {
				start++
			}
			end := start
			for end < len(data) && data[end] >= 32 && data[end] < 127 && data[end] != 0 {
				end++
			}
			if end > start {
				return string(data[start:end]), nil
			}
		}
	}
	return "", errors.New("content identifier not found")
}

func bytesIndex(data, target []byte) int {
	if len(target) == 0 {
		return 0
	}
	for i := 0; i+len(target) <= len(data); i++ {
		match := true
		for j := range target {
			if data[i+j] != target[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
