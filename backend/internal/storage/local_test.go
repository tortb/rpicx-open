package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func newTestStorage(t *testing.T) *LocalStorage {
	t.Helper()
	storage, err := NewLocalStorage(t.TempDir(), "https://cdn.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return storage
}

func TestLocalStorageUploadDownloadDeleteAndURL(t *testing.T) {
	storage := newTestStorage(t)
	ctx := context.Background()
	key := "2026/07/photo.jpg"
	data := "photo-content"
	if err := storage.Upload(ctx, key, strings.NewReader(data), ObjectMetadata{ContentType: "image/jpeg", Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	reader, err := storage.Download(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != data {
		t.Fatalf("download = %q, want %q", got, data)
	}
	url, err := storage.GetPresignedURL(ctx, key, 300)
	if err != nil || url != "https://cdn.example.test/2026%2F07%2Fphoto.jpg" {
		t.Fatalf("url = %q, err = %v", url, err)
	}
	if err := storage.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Download(ctx, key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("download after delete error = %v, want not exist", err)
	}
}

func TestLocalStorageRejectsTraversal(t *testing.T) {
	storage := newTestStorage(t)
	for _, key := range []string{"../outside", "/absolute", "", "."} {
		if err := storage.Upload(context.Background(), key, strings.NewReader("x"), ObjectMetadata{}); !errors.Is(err, ErrInvalidObjectKey) {
			t.Fatalf("upload key %q error = %v", key, err)
		}
	}
	outside := filepath.Join(filepath.Dir(storage.rootDir), "outside")
	if _, err := os.Stat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside file exists: %v", err)
	}
}

func TestLocalStorageConcurrentUploads(t *testing.T) {
	storage := newTestStorage(t)
	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- storage.Upload(context.Background(), "same/object", strings.NewReader("content"), ObjectMetadata{})
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
}
