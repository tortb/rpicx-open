package worker

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"testing"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/storage"
)

type imageStorage struct {
	source  []byte
	uploads map[string][]byte
}

func (s *imageStorage) Upload(_ context.Context, key string, content io.Reader, _ storage.ObjectMetadata) error {
	data, err := io.ReadAll(content)
	if err == nil {
		if s.uploads == nil {
			s.uploads = map[string][]byte{}
		}
		s.uploads[key] = data
	}
	return err
}
func (s *imageStorage) Download(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.source)), nil
}
func (s *imageStorage) Delete(context.Context, string) error { return nil }
func (s *imageStorage) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "", nil
}

type fakeImageProcessor struct{}

func (fakeImageProcessor) Thumbnail(context.Context, []byte, int) ([]byte, error) {
	return []byte("thumb"), nil
}
func (fakeImageProcessor) EncodeWebP(context.Context, []byte) ([]byte, error) {
	return []byte("webp"), nil
}
func (fakeImageProcessor) EncodeAVIF(context.Context, []byte) ([]byte, error) {
	return []byte("avif"), nil
}
func (fakeImageProcessor) ConvertJPEG(context.Context, []byte) ([]byte, error) {
	return []byte("jpeg"), nil
}

type imageMetadataStore struct {
	metadata *model.MediaMetadata
	active   string
}

func (s *imageMetadataStore) Save(_ context.Context, metadata *model.MediaMetadata) error {
	s.metadata = metadata
	return nil
}
func (s *imageMetadataStore) MarkAssetActive(_ context.Context, assetID string) error {
	s.active = assetID
	return nil
}

func jpegSample() []byte {
	var out bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 80), uint8(y * 70), 120, 255})
		}
	}
	_ = jpeg.Encode(&out, img, &jpeg.Options{Quality: 90})
	return out.Bytes()
}

func TestImageWorkerOrchestratesProcessing(t *testing.T) {
	storageEngine := &imageStorage{source: jpegSample()}
	metadataStore := &imageMetadataStore{}
	worker, err := NewImageWorker(storageEngine, fakeImageProcessor{}, metadataStore)
	if err != nil {
		t.Fatal(err)
	}
	assetID := "11111111-1111-1111-1111-111111111111"
	if err := worker.Process(context.Background(), queue.AssetPayload{AssetID: assetID}, "source.jpg"); err != nil {
		t.Fatal(err)
	}
	if len(storageEngine.uploads) != 3 {
		t.Fatalf("derived upload count = %d", len(storageEngine.uploads))
	}
	if metadataStore.metadata == nil || metadataStore.metadata.Width != 2 || metadataStore.metadata.Height != 3 {
		t.Fatalf("metadata = %+v", metadataStore.metadata)
	}
	if metadataStore.metadata.Blurhash == "" || metadataStore.active != assetID {
		t.Fatalf("metadata/active not written: %+v active=%s", metadataStore.metadata, metadataStore.active)
	}
}

func TestImageWorkerRejectsInvalidSource(t *testing.T) {
	worker, err := NewImageWorker(&imageStorage{source: []byte("bad")}, fakeImageProcessor{}, &imageMetadataStore{})
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Process(context.Background(), queue.AssetPayload{AssetID: "bad"}, "source.jpg"); err == nil {
		t.Fatal("expected decode error")
	}
}
