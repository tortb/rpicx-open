package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// ---- 统一 Provider Adapter：复用现有 OSS/COS/S3 SDK 引擎，不重写实现 ----

type ossProvider struct{ engine *OSSStorage }

func (p *ossProvider) TestConnection(ctx context.Context) error { return p.engine.TestConnection(ctx) }
func (p *ossProvider) PutObject(ctx context.Context, req PutObjectRequest) error {
	return p.engine.Upload(ctx, req.Key, req.Content, ObjectMetadata{ContentType: req.ContentType, Size: req.Size})
}
func (p *ossProvider) DeleteObject(ctx context.Context, key string) error {
	return p.engine.Delete(ctx, key)
}
func (p *ossProvider) HeadObject(ctx context.Context, key string) (*ObjectInfo, error) {
	size, err := p.engine.Stat(ctx, key)
	if err != nil {
		return nil, err
	}
	return &ObjectInfo{Key: key, Size: size}, nil
}
func (p *ossProvider) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	return p.engine.Download(ctx, key)
}
func (p *ossProvider) ListObjects(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	result, err := p.engine.client.ListObjectsV2(ctx, &oss.ListObjectsV2Request{
		Bucket:  oss.Ptr(p.engine.bucket),
		Prefix:  oss.Ptr(prefix),
		MaxKeys: 1000,
	})
	if err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}
	items := make([]ObjectInfo, 0, len(result.Contents))
	for _, obj := range result.Contents {
		if obj.Key == nil {
			continue
		}
		item := ObjectInfo{Key: *obj.Key, Size: obj.Size}
		if obj.LastModified != nil {
			item.LastModified = *obj.LastModified
		}
		items = append(items, item)
	}
	return items, nil
}

// S-33：预签名是三家云唯一没走 validateObjectKey 的入口，而 key 会与 BasePath 裸拼，
// `..` 能否越界取决于厂商/SDK 的路径语义 —— 这里统一前置校验，不再依赖外部实现。
func (p *ossProvider) CreatePresignedUploadURL(ctx context.Context, key, contentType string, size int64, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	request := &oss.PutObjectRequest{Bucket: oss.Ptr(p.engine.bucket), Key: oss.Ptr(key)}
	if contentType != "" {
		request.ContentType = oss.Ptr(contentType)
	}
	// 把声明大小固化为 Content-Length 并纳入签名（client 已 WithAdditionalHeaders），
	// 客户端上传的字节数不一致时 OSS 直接 403，从而约束直传对象大小。
	if size > 0 {
		request.ContentLength = oss.Ptr(size)
	}
	result, err := p.engine.client.Presign(ctx, request, func(options *oss.PresignOptions) { options.Expires = expires })
	if err != nil {
		return nil, fmt.Errorf("presign upload: %w", err)
	}
	return &PresignedURL{URL: result.URL, Method: "PUT", Headers: dropAutoLengthHeader(result.SignedHeaders), ExpiresAt: result.Expiration}, nil
}
func (p *ossProvider) CreatePresignedDownloadURL(ctx context.Context, key string, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	url, err := p.engine.GetPresignedURL(ctx, key, int64(expires.Seconds()))
	if err != nil {
		return nil, err
	}
	return &PresignedURL{URL: url, Method: "GET", ExpiresAt: time.Now().Add(expires)}, nil
}

type s3Provider struct{ engine *S3Storage }

func (p *s3Provider) TestConnection(ctx context.Context) error { return p.engine.TestConnection(ctx) }
func (p *s3Provider) PutObject(ctx context.Context, req PutObjectRequest) error {
	return p.engine.Upload(ctx, req.Key, req.Content, ObjectMetadata{ContentType: req.ContentType, Size: req.Size})
}
func (p *s3Provider) DeleteObject(ctx context.Context, key string) error {
	return p.engine.Delete(ctx, key)
}
func (p *s3Provider) HeadObject(ctx context.Context, key string) (*ObjectInfo, error) {
	output, err := p.engine.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(p.engine.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("head object: %w", err)
	}
	info := &ObjectInfo{Key: key}
	if output.ContentLength != nil {
		info.Size = *output.ContentLength
	}
	if output.ContentType != nil {
		info.ContentType = *output.ContentType
	}
	if output.LastModified != nil {
		info.LastModified = *output.LastModified
	}
	return info, nil
}
func (p *s3Provider) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	return p.engine.Download(ctx, key)
}
func (p *s3Provider) ListObjects(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	output, err := p.engine.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(p.engine.bucket), Prefix: aws.String(prefix), MaxKeys: aws.Int32(1000)})
	if err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}
	items := make([]ObjectInfo, 0, len(output.Contents))
	for _, obj := range output.Contents {
		if obj.Key == nil {
			continue
		}
		item := ObjectInfo{Key: *obj.Key}
		if obj.Size != nil {
			item.Size = *obj.Size
		}
		if obj.LastModified != nil {
			item.LastModified = *obj.LastModified
		}
		items = append(items, item)
	}
	return items, nil
}
func (p *s3Provider) CreatePresignedUploadURL(ctx context.Context, key, contentType string, size int64, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	input := &s3.PutObjectInput{Bucket: aws.String(p.engine.bucket), Key: aws.String(key)}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	// Content-Length 会被 SigV4 纳入 SignedHeaders，客户端必须上传恰好声明的
	// 字节数，否则 S3 返回 403，从而约束直传对象大小。
	if size > 0 {
		input.ContentLength = aws.Int64(size)
	}
	request, err := p.engine.presigner.PresignPutObject(ctx, input, func(options *s3.PresignOptions) { options.Expires = expires })
	if err != nil {
		return nil, fmt.Errorf("presign upload: %w", err)
	}
	headers := map[string]string{}
	if request.SignedHeader != nil {
		for k, v := range request.SignedHeader {
			if len(v) > 0 {
				headers[strings.ToLower(k)] = v[0]
			}
		}
	}
	return &PresignedURL{URL: request.URL, Method: "PUT", Headers: dropAutoLengthHeader(headers), ExpiresAt: time.Now().Add(expires)}, nil
}
func (p *s3Provider) CreatePresignedDownloadURL(ctx context.Context, key string, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	url, err := p.engine.GetPresignedURL(ctx, key, int64(expires.Seconds()))
	if err != nil {
		return nil, err
	}
	return &PresignedURL{URL: url, Method: "GET", ExpiresAt: time.Now().Add(expires)}, nil
}

// prefixProvider 为 Provider 增加 BasePath 前缀（不修改现有引擎）。
type prefixProvider struct {
	inner  ObjectStorageProvider
	prefix string
}

func (p *prefixProvider) key(key string) string { return p.prefix + key }
func (p *prefixProvider) TestConnection(ctx context.Context) error {
	return p.inner.TestConnection(ctx)
}
func (p *prefixProvider) PutObject(ctx context.Context, req PutObjectRequest) error {
	req.Key = p.key(req.Key)
	return p.inner.PutObject(ctx, req)
}
func (p *prefixProvider) DeleteObject(ctx context.Context, key string) error {
	return p.inner.DeleteObject(ctx, p.key(key))
}
func (p *prefixProvider) HeadObject(ctx context.Context, key string) (*ObjectInfo, error) {
	info, err := p.inner.HeadObject(ctx, p.key(key))
	if err != nil {
		return nil, err
	}
	info.Key = key
	return info, nil
}
func (p *prefixProvider) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	return p.inner.GetObject(ctx, p.key(key))
}
func (p *prefixProvider) ListObjects(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	items, err := p.inner.ListObjects(ctx, p.key(prefix))
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Key = strings.TrimPrefix(items[i].Key, p.prefix)
	}
	return items, nil
}
func (p *prefixProvider) CreatePresignedUploadURL(ctx context.Context, key, contentType string, size int64, expires time.Duration) (*PresignedURL, error) {
	return p.inner.CreatePresignedUploadURL(ctx, p.key(key), contentType, size, expires)
}
func (p *prefixProvider) CreatePresignedDownloadURL(ctx context.Context, key string, expires time.Duration) (*PresignedURL, error) {
	return p.inner.CreatePresignedDownloadURL(ctx, p.key(key), expires)
}

// dropAutoLengthHeader 从需要客户端显式发送的签名头列表中剔除 Content-Length：
// 它已固化在签名里（客户端上传字节数不符即签名校验失败），而 HTTP 客户端会依据
// 请求体长度自动设置该头，浏览器还不允许脚本设置，透出到前端只会造成误解。
func dropAutoLengthHeader(headers map[string]string) map[string]string {
	for k := range headers {
		if strings.EqualFold(k, "Content-Length") {
			delete(headers, k)
		}
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func lastModifiedFromHeader(header http.Header) time.Time {
	if value := header.Get("Last-Modified"); value != "" {
		if t, err := http.ParseTime(value); err == nil {
			return t
		}
	}
	return time.Time{}
}
