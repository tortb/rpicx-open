package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/storage"
)

type VideoMetadata struct {
	DurationMS int64  `json:"duration_ms"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Codec      string `json:"codec"`
	FrameRate  string `json:"frame_rate"`
}
type VideoToolchain interface {
	Probe(ctx context.Context, input []byte) (VideoMetadata, error)
	Thumbnail(ctx context.Context, input []byte) ([]byte, error)
	PreviewWebP(ctx context.Context, input []byte) ([]byte, error)
	Faststart(ctx context.Context, input []byte) ([]byte, error)
	HLS(ctx context.Context, input []byte) (map[string][]byte, error)
}
type VideoMetadataStore interface {
	Save(ctx context.Context, metadata *model.MediaMetadata) error
	MarkAssetActive(ctx context.Context, assetID string) error
}
type VideoWorker struct {
	storage  storage.StorageEngine
	tools    VideoToolchain
	metadata VideoMetadataStore
}

func NewVideoWorker(engine storage.StorageEngine, tools VideoToolchain, metadata VideoMetadataStore) (*VideoWorker, error) {
	if engine == nil || tools == nil || metadata == nil {
		return nil, errors.New("video worker dependencies are required")
	}
	return &VideoWorker{storage: engine, tools: tools, metadata: metadata}, nil
}
func (w *VideoWorker) Process(ctx context.Context, payload queue.AssetPayload, objectKey string) error {
	reader, err := w.storage.Download(ctx, objectKey)
	if err != nil {
		return fmt.Errorf("download source: %w", err)
	}
	defer reader.Close()
	input, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	info, err := w.tools.Probe(ctx, input)
	if err != nil {
		return fmt.Errorf("probe video: %w", err)
	}
	cover, err := w.tools.Thumbnail(ctx, input)
	if err != nil {
		return err
	}
	preview, err := w.tools.PreviewWebP(ctx, input)
	if err != nil {
		return err
	}
	faststart, err := w.tools.Faststart(ctx, input)
	if err != nil {
		return err
	}
	hls, err := w.tools.HLS(ctx, input)
	if err != nil {
		return err
	}
	base := path.Dir(objectKey) + "/" + path.Base(objectKey) + ".derived/"
	generated := []string{}
	cleanup := func() {
		for _, key := range generated {
			_ = w.storage.Delete(ctx, key)
		}
	}
	put := func(name, contentType string, data []byte) error {
		key := base + name
		if err := w.storage.Upload(ctx, key, bytes.NewReader(data), storage.ObjectMetadata{ContentType: contentType, Size: int64(len(data))}); err != nil {
			return err
		}
		generated = append(generated, key)
		return nil
	}
	if err := put("cover.jpg", "image/jpeg", cover); err != nil {
		cleanup()
		return err
	}
	if err := put("preview.webp", "image/webp", preview); err != nil {
		cleanup()
		return err
	}
	if err := put("faststart.mp4", "video/mp4", faststart); err != nil {
		cleanup()
		return err
	}
	for name, data := range hls {
		if err := put(name, hlsContentType(name), data); err != nil {
			cleanup()
			return err
		}
	}
	metadata := &model.MediaMetadata{AssetID: parseUUID(payload.AssetID), DurationMS: info.DurationMS, Width: info.Width, Height: info.Height, Codec: info.Codec, FrameRate: info.FrameRate, EXIF: datatypes.JSON([]byte(`{}`))}
	if err := w.metadata.Save(ctx, metadata); err != nil {
		cleanup()
		return err
	}
	if err := w.metadata.MarkAssetActive(ctx, payload.AssetID); err != nil {
		cleanup()
		return err
	}
	return nil
}
func hlsContentType(name string) string {
	if path.Ext(name) == ".m3u8" {
		return "application/vnd.apple.mpegurl"
	}
	return "video/mp2t"
}
func parseUUID(value string) uuid.UUID { id, _ := uuid.Parse(value); return id }
