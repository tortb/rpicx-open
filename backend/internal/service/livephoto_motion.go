package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

var ErrInvalidMotionPhoto = errors.New("invalid motion photo")

type MotionPhotoParts struct {
	Cover []byte
	Video []byte
}

func SplitMotionPhoto(data []byte) (MotionPhotoParts, error) {
	if len(data) < 12 || !bytes.Equal(data[:2], []byte{0xff, 0xd8}) {
		return MotionPhotoParts{}, ErrInvalidMotionPhoto
	}
	videoStart := findEmbeddedMP4(data)
	if videoStart < 0 || videoStart <= 2 || videoStart >= len(data) {
		return MotionPhotoParts{}, ErrInvalidMotionPhoto
	}
	// 反向定位 JPEG EOI（FFD9）：它必须紧邻内嵌 MP4 起始位置。
	// 用 -1 作哨兵，否则「未找到 EOI」与「EOI 恰好紧邻 MP4」无法区分，
	// 后者是最常见的合法形态（安卓 Motion Photo 直接拼接在 JPEG 之后）。
	coverEnd := -1
	for i := videoStart - 2; i >= 1; i-- {
		if data[i] == 0xff && data[i+1] == 0xd9 {
			coverEnd = i + 2
			break
		}
	}
	if coverEnd < 0 {
		return MotionPhotoParts{}, ErrInvalidMotionPhoto
	}
	return MotionPhotoParts{Cover: append([]byte(nil), data[:coverEnd]...), Video: append([]byte(nil), data[videoStart:]...)}, nil
}

func findEmbeddedMP4(data []byte) int {
	for i := 4; i+8 <= len(data); i++ {
		if bytes.Equal(data[i:i+4], []byte("ftyp")) {
			return i - 4
		}
	}
	return -1
}

type MotionPhotoStore interface {
	CreateAsset(context.Context, *model.Asset) error
	CreateParts(context.Context, []model.LivePhotoPart) error
}
type AndroidMotionPhotoService struct {
	engine   storage.StorageEngine
	resolver interface {
		Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
	}
	store MotionPhotoStore
}

func NewAndroidMotionPhotoService(engine storage.StorageEngine, store MotionPhotoStore, resolver ...interface {
	Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
}) (*AndroidMotionPhotoService, error) {
	if engine == nil || store == nil {
		return nil, errors.New("motion photo dependencies are required")
	}
	var r interface {
		Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
	}
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &AndroidMotionPhotoService{engine: engine, resolver: r, store: store}, nil
}
// ExtractAndStore 拆分安卓 Motion Photo（JPEG 内嵌 MP4）并落库：
// 返回 live_photo 主资产与 motion 视频资产（供上层分别入队处理）。
func (s *AndroidMotionPhotoService) ExtractAndStore(ctx context.Context, userID, storageConfigID uuid.UUID, originalName string, data []byte) (*model.Asset, *model.Asset, error) {
	if userID == uuid.Nil || storageConfigID == uuid.Nil {
		return nil, nil, errors.New("asset ownership is required")
	}
	parts, err := SplitMotionPhoto(data)
	if err != nil {
		return nil, nil, err
	}
	engine := s.engine
	if s.resolver != nil {
		resolved, resolveErr := s.resolver.Engine(ctx, storageConfigID)
		if resolveErr != nil {
			return nil, nil, resolveErr
		}
		engine = resolved
	}
	base := uuid.NewString()
	coverKey, videoKey := fmt.Sprintf("%s/motion/%s-cover.jpg", userID, base), fmt.Sprintf("%s/motion/%s.mp4", userID, base)
	if err := engine.Upload(ctx, coverKey, bytes.NewReader(parts.Cover), storage.ObjectMetadata{ContentType: "image/jpeg", Size: int64(len(parts.Cover))}); err != nil {
		return nil, nil, err
	}
	if err := engine.Upload(ctx, videoKey, bytes.NewReader(parts.Video), storage.ObjectMetadata{ContentType: "video/mp4", Size: int64(len(parts.Video))}); err != nil {
		_ = engine.Delete(ctx, coverKey)
		return nil, nil, err
	}
	asset := &model.Asset{ID: uuid.New(), UserID: userID, StorageConfigID: storageConfigID, ObjectKey: coverKey, OriginalName: originalName, MediaType: "live_photo", MIMEType: "image/jpeg+video/mp4", SizeBytes: int64(len(data)), Status: "pending"}
	motionAsset := &model.Asset{ID: uuid.New(), UserID: userID, StorageConfigID: storageConfigID, ObjectKey: videoKey, OriginalName: originalName + ".mp4", MediaType: "video", MIMEType: "video/mp4", SizeBytes: int64(len(parts.Video)), Status: "pending"}
	if err := s.store.CreateAsset(ctx, asset); err != nil {
		_ = engine.Delete(ctx, coverKey)
		_ = engine.Delete(ctx, videoKey)
		return nil, nil, err
	}
	if err := s.store.CreateAsset(ctx, motionAsset); err != nil {
		_ = engine.Delete(ctx, coverKey)
		_ = engine.Delete(ctx, videoKey)
		return nil, nil, err
	}
	if err := s.store.CreateParts(ctx, []model.LivePhotoPart{{LiveAssetID: asset.ID, AssetID: asset.ID, Role: "photo"}, {LiveAssetID: asset.ID, AssetID: motionAsset.ID, Role: "motion"}}); err != nil {
		return nil, nil, err
	}
	return asset, motionAsset, nil
}
