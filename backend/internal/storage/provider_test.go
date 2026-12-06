package storage

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

var _ ObjectStorageProvider = (*MemoryProvider)(nil)

func TestMemoryProviderCRUD(t *testing.T) {
	provider := NewMemoryProvider()
	ctx := context.Background()

	if err := provider.PutObject(ctx, PutObjectRequest{Key: "a/b.txt", Content: bytes.NewReader([]byte("hello")), ContentType: "text/plain", Size: 5}); err != nil {
		t.Fatal(err)
	}
	info, err := provider.HeadObject(ctx, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != 5 || info.ContentType != "text/plain" {
		t.Errorf("unexpected head: %+v", info)
	}
	body, err := provider.GetObject(ctx, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != "hello" {
		t.Errorf("unexpected content %q", data)
	}
	items, err := provider.ListObjects(ctx, "a/")
	if err != nil || len(items) != 1 {
		t.Fatalf("list = %v, err = %v", items, err)
	}
	if err := provider.DeleteObject(ctx, "a/b.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.HeadObject(ctx, "a/b.txt"); err == nil {
		t.Error("expected not found after delete")
	}
}

func TestMemoryProviderPresign(t *testing.T) {
	provider := NewMemoryProvider()
	ctx := context.Background()
	upload, err := provider.CreatePresignedUploadURL(ctx, "k/1.jpg", "image/jpeg", 1024, 900)
	if err != nil {
		t.Fatal(err)
	}
	if upload.Method != "PUT" || !strings.Contains(upload.URL, "/upload/k/1.jpg") {
		t.Errorf("unexpected upload url: %+v", upload)
	}
	if upload.Headers["Content-Type"] != "image/jpeg" {
		t.Errorf("upload headers should include content type: %+v", upload.Headers)
	}
	download, err := provider.CreatePresignedDownloadURL(ctx, "k/1.jpg", 3600)
	if err != nil {
		t.Fatal(err)
	}
	if download.Method != "GET" || !strings.Contains(download.URL, "/download/k/1.jpg") {
		t.Errorf("unexpected download url: %+v", download)
	}
}

func TestNewProviderRejectsUnsupported(t *testing.T) {
	if _, err := NewProvider(context.Background(), ProviderConfig{Provider: "minio"}); err == nil {
		t.Error("expected unsupported provider error")
	}
}

func TestNewProviderRequiresConfig(t *testing.T) {
	if _, err := NewProvider(context.Background(), ProviderConfig{Provider: "oss", Bucket: "b", Region: "r"}); err == nil {
		t.Error("expected credential error for oss")
	}
	if _, err := NewProvider(context.Background(), ProviderConfig{Provider: "cos", Bucket: "b"}); err == nil {
		t.Error("expected credential error for cos")
	}
}

func TestPrefixProvider(t *testing.T) {
	inner := NewMemoryProvider()
	provider := &prefixProvider{inner: inner, prefix: "base/"}
	ctx := context.Background()
	if err := provider.PutObject(ctx, PutObjectRequest{Key: "x.txt", Content: strings.NewReader("hi")}); err != nil {
		t.Fatal(err)
	}
	if _, err := inner.HeadObject(ctx, "base/x.txt"); err != nil {
		t.Fatal("object should be stored under prefix")
	}
	info, err := provider.HeadObject(ctx, "x.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Key != "x.txt" {
		t.Errorf("head key should strip prefix, got %q", info.Key)
	}
	items, err := provider.ListObjects(ctx, "")
	if err != nil || len(items) != 1 {
		t.Fatalf("list = %v, err = %v", items, err)
	}
	if items[0].Key != "x.txt" {
		t.Errorf("list key should strip prefix, got %q", items[0].Key)
	}
}

// ROS 一键配置存的 provider 是 aliyun_oss：上传/下载/审核都经 NewProvider 构建，
// 若分支只认 "oss"，用户「已连接」后第一次读写就会失败。
func TestNewProviderAcceptsAliyunOSS(t *testing.T) {
	for _, provider := range []string{"oss"} {
		built, err := NewProvider(context.Background(), ProviderConfig{
			Provider: provider, Region: "cn-hangzhou", Bucket: "fogpic-oss-demo",
			BasePath:    "uploads",
			Credentials: map[string]string{"access_key": "LTAIexample", "secret_key": "secretexample"},
		})
		if err != nil {
			t.Fatalf("provider=%s 构建失败：%v", provider, err)
		}
		if _, ok := built.(*prefixProvider); !ok {
			t.Errorf("provider=%s 应套上目录前缀包装，实际 %T", provider, built)
		}
	}
	if _, err := NewProvider(context.Background(), ProviderConfig{Provider: "tencent_cos"}); err == nil {
		t.Error("未登记的 provider 必须被拒绝")
	}
}
