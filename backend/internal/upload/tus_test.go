package upload

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTusResumeAndMerge(t *testing.T) {
	store := NewMemoryTusStore()
	service, err := NewTusService(store, store)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	session, err := service.Init(context.Background(), userID, "large.mp4", "video", "", "", 6, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.UploadChunk(context.Background(), session.ID, userID, 0, strings.NewReader("abc"))
	if err != nil || updated.Offset != 3 {
		t.Fatalf("first chunk = %+v, err = %v", updated, err)
	}
	if _, err := service.UploadChunk(context.Background(), session.ID, userID, 0, strings.NewReader("abc")); !errors.Is(err, ErrOffsetMismatch) {
		t.Fatalf("wrong offset error = %v", err)
	}
	updated, err = service.UploadChunk(context.Background(), session.ID, userID, 3, strings.NewReader("def"))
	if err != nil || updated.Offset != 6 {
		t.Fatalf("second chunk = %+v, err = %v", updated, err)
	}
	var merged string
	if err := service.Merge(context.Background(), session.ID, userID, func(_ context.Context, _ TusSession, reader io.Reader) error {
		data, err := io.ReadAll(reader)
		merged = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if merged != "abcdef" {
		t.Fatalf("merged = %q", merged)
	}
	if _, err := store.Get(context.Background(), session.ID); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("session after merge error = %v", err)
	}
}

func TestTusRejectsWrongUserAndIncompleteMerge(t *testing.T) {
	store := NewMemoryTusStore()
	service, err := NewTusService(store, store)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	session, err := service.Init(context.Background(), userID, "file.jpg", "image", "", "", 2, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UploadChunk(context.Background(), session.ID, uuid.New(), 0, strings.NewReader("x")); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("wrong user error = %v", err)
	}
	if err := service.Merge(context.Background(), session.ID, userID, func(context.Context, TusSession, io.Reader) error { return nil }); err == nil {
		t.Fatal("expected incomplete merge error")
	}
}
