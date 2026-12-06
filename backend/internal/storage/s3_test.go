package storage

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

func TestValidateObjectKey(t *testing.T) {
	valid := []string{"photo.jpg", "2026/07/photo.jpg"}
	for _, key := range valid {
		if err := validateObjectKey(key); err != nil {
			t.Errorf("valid key %q rejected: %v", key, err)
		}
	}
	invalid := []string{"", "/photo.jpg", "../photo.jpg", "a/../photo.jpg", "a\\photo.jpg", "a//photo.jpg"}
	for _, key := range invalid {
		if !errors.Is(validateObjectKey(key), ErrInvalidObjectKey) {
			t.Errorf("invalid key %q was accepted", key)
		}
	}
}

func TestNewS3StorageRequiresConfiguration(t *testing.T) {
	if _, err := NewS3Storage(context.Background(), S3Config{}); err == nil {
		t.Fatal("expected missing bucket error")
	}
	if _, err := NewS3Storage(context.Background(), S3Config{Bucket: "bucket"}); err == nil {
		t.Fatal("expected missing region error")
	}
}

// 自定义 endpoint 必须生效且保持 path-style 寻址（原实现经 HostnameImmutable 的
// legacy resolver 等价于强制 path-style；迁移到 BaseEndpoint 不得改变请求目标）。
// 用主机名端点才能区分寻址方式（虚拟主机风格会把 bucket 拼进 host）；预签名不产生
// 真实网络请求。反证：去掉强制 path-style 后本用例会因 host 变为 demo-bucket.* 而失败。
func TestS3CustomEndpointPresignStaysPathStyle(t *testing.T) {
	ctx := context.Background()
	store, err := NewS3Storage(ctx, S3Config{
		Endpoint: "https://s3.amazonaws.com", Region: "us-east-1", Bucket: "demo-bucket",
		AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "secret",
	})
	if err != nil {
		t.Fatalf("NewS3Storage: %v", err)
	}
	presigned, err := store.GetPresignedURL(ctx, "2026/07/photo.jpg", 300)
	if err != nil {
		t.Fatalf("GetPresignedURL: %v", err)
	}
	parsed, err := url.Parse(presigned)
	if err != nil {
		t.Fatalf("parse presigned URL: %v", err)
	}
	if parsed.Host != "s3.amazonaws.com" {
		t.Fatalf("custom endpoint not used, host = %q", parsed.Host)
	}
	if parsed.Path != "/demo-bucket/2026/07/photo.jpg" {
		t.Fatalf("expected path-style addressing, path = %q", parsed.Path)
	}
}
