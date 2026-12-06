package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ObjectInfo 对象元信息。
type ObjectInfo struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	ContentType  string    `json:"content_type"`
	LastModified time.Time `json:"last_modified"`
}

// PresignedURL 预签名 URL（浏览器/客户端直传或直下，服务器不代理文件内容）。
type PresignedURL struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// PutObjectRequest 上传对象请求。
type PutObjectRequest struct {
	Key         string
	Content     io.Reader
	ContentType string
	Size        int64
}

// ObjectStorageProvider 统一对象存储 Provider 抽象。
// OSS/COS/S3 均通过 Adapter 接入该接口（复用现有官方 SDK 实现，不重写）。
type ObjectStorageProvider interface {
	TestConnection(ctx context.Context) error
	PutObject(ctx context.Context, req PutObjectRequest) error
	DeleteObject(ctx context.Context, key string) error
	HeadObject(ctx context.Context, key string) (*ObjectInfo, error)
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	ListObjects(ctx context.Context, prefix string) ([]ObjectInfo, error)
	// CreatePresignedUploadURL 生成直传签名。size 会被固化进签名（Content-Length），
	// 客户端必须上传恰好该字节数，否则对象存储校验签名失败——避免签名 URL 被用来
	// 写入任意大小的对象（占用存储/带宽）。
	CreatePresignedUploadURL(ctx context.Context, key, contentType string, size int64, expires time.Duration) (*PresignedURL, error)
	CreatePresignedDownloadURL(ctx context.Context, key string, expires time.Duration) (*PresignedURL, error)
}

// ProviderConfig 构建 Provider 的配置（凭证由调用方解密后传入）。
type ProviderConfig struct {
	Provider    string // oss / s3
	Endpoint    string
	Bucket      string
	Region      string
	BasePath    string
	Credentials map[string]string
}

// NewProvider 构建统一 ObjectStorageProvider：
// 复用现有 OSSStorage/S3Storage（官方 SDK），以 Adapter 方式接入接口。
func NewProvider(ctx context.Context, cfg ProviderConfig) (ObjectStorageProvider, error) {
	var engine ObjectStorageProvider
	switch cfg.Provider {
	// aliyun_oss（ROS 一键创建的 RAM 子用户）与用户手填的 oss 走同一套 SDK 与凭证字段。
	case "oss":
		raw, err := NewOSSStorage(ctx, OSSConfig{
			Endpoint:        cfg.Endpoint,
			Region:          cfg.Region,
			Bucket:          cfg.Bucket,
			AccessKeyID:     cfg.Credentials["access_key"],
			AccessKeySecret: cfg.Credentials["secret_key"],
			SecurityToken:   cfg.Credentials["security_token"],
		})
		if err != nil {
			return nil, err
		}
		engine = &ossProvider{engine: raw}
	case "s3":
		raw, err := NewS3Storage(ctx, S3Config{
			Endpoint:        cfg.Endpoint,
			Region:          cfg.Region,
			Bucket:          cfg.Bucket,
			AccessKeyID:     cfg.Credentials["access_key"],
			SecretAccessKey: cfg.Credentials["secret_key"],
			SessionToken:    cfg.Credentials["session_token"],
			UsePathStyle:    cfg.Credentials["use_path_style"] == "true",
		})
		if err != nil {
			return nil, err
		}
		engine = &s3Provider{engine: raw}
	default:
		return nil, errors.New("unsupported storage provider")
	}
	if cfg.BasePath != "" {
		return &prefixProvider{inner: engine, prefix: cfg.BasePath}, nil
	}
	return engine, nil
}
