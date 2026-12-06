package worker

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/storage"
)

type videoStorage struct{ uploads map[string][]byte }

func (s *videoStorage) Upload(_ context.Context, key string, r io.Reader, _ storage.ObjectMetadata) error {
	data, err := io.ReadAll(r)
	if s.uploads == nil {
		s.uploads = map[string][]byte{}
	}
	s.uploads[key] = data
	return err
}
func (s *videoStorage) Download(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader([]byte("video"))), nil
}
func (s *videoStorage) Delete(context.Context, string) error { return nil }
func (s *videoStorage) GetPresignedURL(context.Context, string, int64) (string, error) {
	return "", nil
}

type fakeVideoTools struct{}

func (fakeVideoTools) Probe(context.Context, []byte) (VideoMetadata, error) {
	return VideoMetadata{DurationMS: 1000, Width: 1920, Height: 1080, Codec: "h264", FrameRate: "30"}, nil
}
func (fakeVideoTools) Thumbnail(context.Context, []byte) ([]byte, error) { return []byte("cover"), nil }
func (fakeVideoTools) PreviewWebP(context.Context, []byte) ([]byte, error) {
	return []byte("preview"), nil
}
func (fakeVideoTools) Faststart(context.Context, []byte) ([]byte, error) {
	return []byte("faststart"), nil
}
func (fakeVideoTools) HLS(context.Context, []byte) (map[string][]byte, error) {
	return map[string][]byte{"index.m3u8": []byte("#EXTM3U"), "seg-000.ts": []byte("segment")}, nil
}

type videoMetadataStore struct {
	metadata *model.MediaMetadata
	active   string
}

func (s *videoMetadataStore) Save(_ context.Context, metadata *model.MediaMetadata) error {
	s.metadata = metadata
	return nil
}
func (s *videoMetadataStore) MarkAssetActive(_ context.Context, id string) error {
	s.active = id
	return nil
}
func TestVideoWorkerOrchestratesOutputs(t *testing.T) {
	storageEngine, metadataStore := &videoStorage{}, &videoMetadataStore{}
	worker, err := NewVideoWorker(storageEngine, fakeVideoTools{}, metadataStore)
	if err != nil {
		t.Fatal(err)
	}
	id := "11111111-1111-1111-1111-111111111111"
	if err := worker.Process(context.Background(), queue.AssetPayload{AssetID: id}, "videos/source.mp4"); err != nil {
		t.Fatal(err)
	}
	if len(storageEngine.uploads) != 5 {
		t.Fatalf("uploads=%d", len(storageEngine.uploads))
	}
	if metadataStore.metadata.DurationMS != 1000 || metadataStore.active != id {
		t.Fatalf("metadata=%+v active=%s", metadataStore.metadata, metadataStore.active)
	}
}
