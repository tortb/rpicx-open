package worker

import (
	"context"
	"testing"
	"time"

	"github.com/rpicx-open/backend/internal/queue"
)

type realImageProcessorWithoutAVIF struct{ vips *VipsImageProcessor }

func (p realImageProcessorWithoutAVIF) Thumbnail(ctx context.Context, input []byte, width int) ([]byte, error) {
	return p.vips.Thumbnail(ctx, input, width)
}
func (p realImageProcessorWithoutAVIF) EncodeWebP(ctx context.Context, input []byte) ([]byte, error) {
	return p.vips.EncodeWebP(ctx, input)
}
func (realImageProcessorWithoutAVIF) EncodeAVIF(context.Context, []byte) ([]byte, error) {
	return []byte("avif-placeholder-for-metadata-test"), nil
}
func (p realImageProcessorWithoutAVIF) ConvertJPEG(ctx context.Context, input []byte) ([]byte, error) {
	return p.vips.ConvertJPEG(ctx, input)
}

func TestImageWorkerRealVipsPreservesEXIFMetadata(t *testing.T) {
	processor, err := NewVipsImageProcessor("vips", 30*time.Second)
	if err != nil {
		t.Skip(err)
	}
	source := jpegWithEXIF(t)
	storageEngine := &imageStorage{source: source}
	metadataStore := &imageMetadataStore{}
	imageWorker, err := NewImageWorker(storageEngine, realImageProcessorWithoutAVIF{vips: processor}, metadataStore)
	if err != nil {
		t.Fatal(err)
	}
	assetID := "11111111-1111-1111-1111-111111111111"
	if err := imageWorker.Process(context.Background(), queue.AssetPayload{AssetID: assetID}, "source.jpg"); err != nil {
		t.Fatal(err)
	}
	if metadataStore.metadata == nil || metadataStore.metadata.Latitude == nil || metadataStore.metadata.Longitude == nil {
		t.Fatalf("EXIF coordinates missing: %+v", metadataStore.metadata)
	}
	if metadataStore.metadata.ISO != 200 || metadataStore.metadata.CameraMake != "Apple" || metadataStore.metadata.ShutterSpeed != "1/125" {
		t.Fatalf("EXIF metadata=%+v", metadataStore.metadata)
	}
	if metadataStore.active != assetID {
		t.Fatalf("asset status=%q", metadataStore.active)
	}
}
