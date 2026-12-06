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

// P2 回归：分片必须在写盘前按「声明长度」截断，越界后回收已落盘分片。
// 原实现先无条件 Append、后才判 next > session.Size，
// 攻击者声明 Upload-Length: 1 再 PATCH 一个超大请求体，
// 即可把任意字节写进分片目录且不计任何配额 —— 认证用户可稳定耗尽服务器磁盘。
func TestTusOverSizedChunkIsRejectedAndNotRetained(t *testing.T) {
	store := NewMemoryTusStore()
	service, err := NewTusService(store, store)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	session, err := service.Init(context.Background(), userID, "tiny.jpg", "image", "", "", 1, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}

	oversized := strings.Repeat("x", 64*1024)
	if _, err := service.UploadChunk(context.Background(), session.ID, userID, 0, strings.NewReader(oversized)); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("越界分片应返回 ErrFileTooLarge，实际：%v", err)
	}

	// 越界后不得残留分片字节：读不到内容（或读到空）才算回收干净。
	reader, readErr := store.Reader(context.Background(), session.ID)
	if readErr == nil {
		data, _ := io.ReadAll(reader)
		reader.Close()
		if len(data) != 0 {
			t.Fatalf("越界分片仍被保留，残留 %d 字节（P2 回归失败）", len(data))
		}
	}

	// 合法长度仍必须能正常续传（修复不得挡住正常路径）。
	normal, err := service.Init(context.Background(), userID, "ok.jpg", "image", "", "", 4, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.UploadChunk(context.Background(), normal.ID, userID, 0, strings.NewReader("abcd"))
	if err != nil || updated.Offset != 4 {
		t.Fatalf("合法分片被拒绝：%+v err=%v", updated, err)
	}
}

// 对照：越界判定按「剩余可写字节」而非整文件大小；已完成的合法分段不受影响。
func TestTusPartialChunksWithinDeclaredSizeStillWork(t *testing.T) {
	store := NewMemoryTusStore()
	service, err := NewTusService(store, store)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	session, err := service.Init(context.Background(), userID, "two-part.bin", "image", "", "", 6, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := service.UploadChunk(context.Background(), session.ID, userID, 0, strings.NewReader("abc")); err != nil || got.Offset != 3 {
		t.Fatalf("首段失败：%+v err=%v", got, err)
	}
	// 已写 3 字节、声明 6 字节，再传 4 字节即越界：必须拒绝。
	if _, err := service.UploadChunk(context.Background(), session.ID, userID, 3, strings.NewReader("abcd")); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("超出剩余可写字节应被拒绝，实际：%v", err)
	}
	// 越界分片按既有设计连带回收会话分片（与 TTL 过期路径同口径），
	// 因此后续 PATCH 不再命中该会话，而不是把越界字节留在盘上。
	if _, err := service.UploadChunk(context.Background(), session.ID, userID, 3, strings.NewReader("def")); !errors.Is(err, ErrUploadNotFound) {
		t.Fatalf("越界后会话应已回收，实际：%v", err)
	}

	// 独立会话：按声明长度分段续传必须正常完成。
	second, err := service.Init(context.Background(), userID, "ok.bin", "image", "", "", 6, time.Hour, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := service.UploadChunk(context.Background(), second.ID, userID, 0, strings.NewReader("abc")); err != nil || got.Offset != 3 {
		t.Fatalf("正常首段被拒绝：%+v err=%v", got, err)
	}
	if got, err := service.UploadChunk(context.Background(), second.ID, userID, 3, strings.NewReader("def")); err != nil || got.Offset != 6 {
		t.Fatalf("正常尾段被拒绝：%+v err=%v", got, err)
	}
}
