package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/png"
	"io"

	"github.com/bbrks/go-blurhash"
	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/storage"
)

type ImageProcessor interface {
	Thumbnail(ctx context.Context, input []byte, width int) ([]byte, error)
	EncodeWebP(ctx context.Context, input []byte) ([]byte, error)
	EncodeAVIF(ctx context.Context, input []byte) ([]byte, error)
	// ConvertJPEG 把 vips 可解码输入（含 HEIC/HEIF）归一化为 JPEG。
	ConvertJPEG(ctx context.Context, input []byte) ([]byte, error)
}

type MediaMetadataStore interface {
	Save(ctx context.Context, metadata *model.MediaMetadata) error
	MarkAssetActive(ctx context.Context, assetID string) error
}

type ImageWorker struct {
	storage   storage.StorageEngine
	processor ImageProcessor
	metadata  MediaMetadataStore
}

func NewImageWorker(storageEngine storage.StorageEngine, processor ImageProcessor, metadata MediaMetadataStore) (*ImageWorker, error) {
	if storageEngine == nil || processor == nil || metadata == nil {
		return nil, errors.New("image worker dependencies are required")
	}
	return &ImageWorker{storage: storageEngine, processor: processor, metadata: metadata}, nil
}

func (w *ImageWorker) Process(ctx context.Context, payload queue.AssetPayload, objectKey string) error {
	reader, err := w.storage.Download(ctx, objectKey)
	if err != nil {
		return fmt.Errorf("download source: %w", err)
	}
	defer reader.Close()
	input, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("read source: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(input))
	inputForExif := input
	if err != nil {
		// HEIC/HEIF 等标准库无法解码的格式：用 vips 归一化为 JPEG 后再解码，
		// 派生图（thumb/webp/avif）仍直接基于原始输入（vips 原生支持 libheif）。
		jpegData, convErr := w.processor.ConvertJPEG(ctx, input)
		if convErr != nil {
			return fmt.Errorf("decode image: %w (vips convert: %v)", err, convErr)
		}
		img, _, err = image.Decode(bytes.NewReader(jpegData))
		if err != nil {
			return fmt.Errorf("decode image after convert: %w", err)
		}
		inputForExif = jpegData
	}
	thumb, err := w.processor.Thumbnail(ctx, input, 300)
	if err != nil {
		return fmt.Errorf("thumbnail: %w", err)
	}
	webp, err := w.processor.EncodeWebP(ctx, input)
	if err != nil {
		return fmt.Errorf("webp: %w", err)
	}
	avif, err := w.processor.EncodeAVIF(ctx, input)
	if err != nil {
		return fmt.Errorf("avif: %w", err)
	}
	base := objectKey + ".derived/"
	derived := map[string]struct {
		data        []byte
		contentType string
	}{"thumb.jpg": {data: thumb, contentType: "image/jpeg"}, "image.webp": {data: webp, contentType: "image/webp"}, "image.avif": {data: avif, contentType: "image/avif"}}
	for key, item := range derived {
		if err := w.storage.Upload(ctx, base+key, bytes.NewReader(item.data), storage.ObjectMetadata{ContentType: item.contentType, Size: int64(len(item.data))}); err != nil {
			return fmt.Errorf("upload derived %s: %w", key, err)
		}
	}
	exif, err := parseJPEGEXIF(inputForExif)
	if err != nil {
		return fmt.Errorf("parse EXIF: %w", err)
	}
	metadata := &model.MediaMetadata{AssetID: uuidFromString(payload.AssetID), Width: img.Bounds().Dx(), Height: img.Bounds().Dy(), EXIF: exifJSON(exif), Latitude: exif.Latitude, Longitude: exif.Longitude, CameraMake: exif.CameraMake, CameraModel: exif.CameraModel, ISO: exif.ISO, FocalLength: exif.FocalLength, ShutterSpeed: exif.ShutterSpeed, Blurhash: calculateBlurhash(img)}
	if err := w.metadata.Save(ctx, metadata); err != nil {
		return err
	}
	return w.metadata.MarkAssetActive(ctx, payload.AssetID)
}

func calculateBlurhash(img image.Image) string {
	hash, err := blurhash.Encode(4, 3, img)
	if err != nil {
		return ""
	}
	return hash
}
func uuidFromString(value string) uuid.UUID { id, _ := uuid.Parse(value); return id }
