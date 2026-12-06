package storage

import (
	"context"
	"io"
)

type ObjectMetadata struct {
	ContentType string
	Size        int64
}

type StorageEngine interface {
	Upload(ctx context.Context, objectKey string, content io.Reader, metadata ObjectMetadata) error
	Download(ctx context.Context, objectKey string) (io.ReadCloser, error)
	Delete(ctx context.Context, objectKey string) error
	GetPresignedURL(ctx context.Context, objectKey string, expirySeconds int64) (string, error)
}
