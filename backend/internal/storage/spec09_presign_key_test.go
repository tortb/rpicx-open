package storage

import (
	"context"
	"errors"
	"testing"
	"time"
)

// S-33 回归：三家云的预签名入口都必须先过 validateObjectKey。
// 预签名是唯一绕开该校验的路径（Upload/Download/Delete/Stat 都有），而 key 会与
// BasePath 裸拼后直接进签名，越界与否就只剩厂商/SDK 对 `..` 的路径语义说了算。
func TestPresignRejectsTraversalObjectKeys(t *testing.T) {
	malicious := []string{"", "/absolute/key", "a//b", "../other-prefix/x.jpg", "pfx/../../etc/x", "back\\slash"}
	ctx := context.Background()
	expires := time.Hour

	providers := []struct {
		name     string
		upload   func(key string) error
		download func(key string) error
	}{
		{
			name: "oss",
			upload: func(k string) error {
				_, err := (&ossProvider{engine: &OSSStorage{bucket: "b"}}).CreatePresignedUploadURL(ctx, k, "image/jpeg", 10, expires)
				return err
			},
			download: func(k string) error {
				_, err := (&ossProvider{engine: &OSSStorage{bucket: "b"}}).CreatePresignedDownloadURL(ctx, k, expires)
				return err
			},
		},
		{
			name: "s3",
			upload: func(k string) error {
				_, err := (&s3Provider{engine: &S3Storage{bucket: "b"}}).CreatePresignedUploadURL(ctx, k, "image/jpeg", 10, expires)
				return err
			},
			download: func(k string) error {
				_, err := (&s3Provider{engine: &S3Storage{bucket: "b"}}).CreatePresignedDownloadURL(ctx, k, expires)
				return err
			},
		},
	}
	for _, provider := range providers {
		for _, key := range malicious {
			for _, call := range []struct {
				verb string
				run  func(string) error
			}{{"upload", provider.upload}, {"download", provider.download}} {
				err := call.run(key)
				if !errors.Is(err, ErrInvalidObjectKey) {
					t.Fatalf("%s %s key=%q: 应被对象键校验拒绝，got %v", provider.name, call.verb, key, err)
				}
			}
		}
	}
}
