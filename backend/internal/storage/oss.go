package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

type OSSConfig struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	AccessKeySecret string
	SecurityToken   string
}

type OSSStorage struct {
	client *oss.Client
	bucket string
}

func NewOSSStorage(ctx context.Context, cfg OSSConfig) (*OSSStorage, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, errors.New("bucket is required")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, errors.New("region is required")
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.AccessKeySecret) == "" {
		return nil, errors.New("access key credentials are required")
	}
	if err := ValidateEndpointForProvider(ctx, "oss", cfg.Endpoint, cfg.Bucket); err != nil {
		return nil, fmt.Errorf("invalid oss endpoint: %w", err)
	}
	provider := credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.AccessKeySecret, cfg.SecurityToken)
	// AdditionalHeaders 让 content-length 参与签名（OSS 默认只签 x-oss-*、Content-Type、
	// Content-MD5），用于约束 presigned PUT 的对象大小。仅当请求头里确实带该头时才会被
	// 纳入签名，故对 GET/HEAD/DELETE 等操作无影响。
	ossCfg := oss.LoadDefaultConfig().WithCredentialsProvider(provider).WithRegion(cfg.Region).
		WithHttpClient(&http.Client{Transport: guardedTransport()}).
		WithAdditionalHeaders([]string{"content-length"})
	if cfg.Endpoint != "" {
		normalized := normalizeOSSEndpoint(cfg.Endpoint, &cfg.Bucket)
		ossCfg = ossCfg.WithEndpoint(normalized)
		// 自定义域名（非 *.aliyuncs.com，如 CDN 加速域名 cdn.example.com）需按
		// 绑定域名模式访问：Host=域名本身、路径=/<key>（域名已在 OSS 控制台绑定
		// bucket）；默认的 virtual-hosted 模式会拼成 bucket.域名 导致解析失败。
		if isCustomOSSEndpoint(normalized) {
			ossCfg = ossCfg.WithUseCName(true)
		}
	}
	return &OSSStorage{client: oss.NewClient(ossCfg), bucket: cfg.Bucket}, nil
}

// isCustomOSSEndpoint 判断规范化后的 endpoint 是否为自定义域名。
func isCustomOSSEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return false
	}
	return !strings.HasSuffix(strings.ToLower(u.Host), ".aliyuncs.com")
}

// normalizeOSSEndpoint 规范化用户填写的 OSS endpoint：
//  1. 自动补 https:// 前缀；
//  2. 补全 .aliyuncs.com 域名后缀（如 oss-cn-hangzhou → oss-cn-hangzhou.aliyuncs.com）；
//  3. 若 endpoint 形如 bucket.oss-cn-xxx（把 bucket 误写进 endpoint），剥离出 bucket 前缀，
//     仅保留 region 端点，避免 DNS 解析失败。
func normalizeOSSEndpoint(endpoint string, bucket *string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return endpoint
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return endpoint
	}
	host := strings.ToLower(u.Host)
	if strings.Contains(host, ".aliyuncs.com") {
		return endpoint
	}
	// 形如 fogpic.oss-cn-hangzhou：bucket 误写在 endpoint 前缀中
	if idx := strings.Index(host, ".oss-"); idx > 0 && !strings.HasPrefix(host, "oss-") {
		if bucket != nil && *bucket == "" {
			*bucket = host[:idx]
		}
		host = host[idx+1:]
	}
	// 仅对 region 端点（oss-cn-xxx）补全 .aliyuncs.com 后缀；自定义域名
	// （如 CDN 加速域名 cdn.example.com）原样保留，SDK 直接以该域名作 Host。
	if strings.HasPrefix(host, "oss-") && !strings.HasSuffix(host, ".aliyuncs.com") {
		host += ".aliyuncs.com"
	}
	u.Host = host
	return u.String()
}

func (s *OSSStorage) Upload(ctx context.Context, objectKey string, content io.Reader, metadata ObjectMetadata) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}
	if content == nil {
		return errors.New("content is required")
	}
	request := &oss.PutObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(objectKey), Body: content}
	if metadata.ContentType != "" {
		request.ContentType = oss.Ptr(metadata.ContentType)
	}
	if metadata.Size >= 0 {
		request.ContentLength = oss.Ptr(metadata.Size)
	}
	if _, err := s.client.PutObject(ctx, request); err != nil {
		return fmt.Errorf("put object: %w", err)
	}
	return nil
}

func (s *OSSStorage) Download(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return nil, err
	}
	result, err := s.client.GetObject(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(objectKey)})
	if err != nil {
		return nil, fmt.Errorf("get object: %w", err)
	}
	return result.Body, nil
}

// Stat 返回对象总大小（字节）。注意不能用 HeadObject：自定义域名/CDN
// 加速域名（如 cdn.example.com）对带签名的 HEAD 请求在边缘直接拒绝
// （403 BadErrorResponse），而 GET+Range 走签名透传回源正常。因此用
// Range: bytes=0-0 的 GET 请求，从 Content-Range 解析总大小，仅传输 1 字节。
func (s *OSSStorage) Stat(ctx context.Context, objectKey string) (int64, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return 0, err
	}
	result, err := s.client.GetObject(ctx, &oss.GetObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(objectKey),
		Range:  oss.Ptr("bytes=0-0"),
	})
	if err != nil {
		return 0, fmt.Errorf("stat object: %w", err)
	}
	defer result.Body.Close()
	if result.ContentRange != nil {
		if parsed, ok := ParseContentRange(*result.ContentRange); ok {
			return parsed.Total, nil
		}
	}
	if result.ContentLength >= 0 {
		return result.ContentLength, nil
	}
	return 0, errors.New("unknown object size")
}

// DownloadRange 支持 HTTP Range 请求：把 Range 头原样透传给 OSS，OSS 对
// 合法区间返回 206 + Content-Range（Partial=true）；Range 无效时 OSS 忽略
// 并返回全文（无 Content-Range，Partial=false），调用方据此回退 200。
// 该能力让 /media/ 上的视频/大文件支持 seek 与按需缓冲（阿里云 CDN 回源
// 与后端反代路径均受益）。
func (s *OSSStorage) DownloadRange(ctx context.Context, objectKey, rangeHeader string) (io.ReadCloser, ObjectRange, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return nil, ObjectRange{}, err
	}
	if strings.TrimSpace(rangeHeader) == "" {
		return nil, ObjectRange{}, errors.New("range header is required")
	}
	result, err := s.client.GetObject(ctx, &oss.GetObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(objectKey),
		Range:  &rangeHeader,
	})
	if err != nil {
		return nil, ObjectRange{}, fmt.Errorf("get object range: %w", err)
	}
	info := ObjectRange{}
	if result.ContentRange != nil {
		if parsed, ok := ParseContentRange(*result.ContentRange); ok {
			info = parsed
		}
	}
	// 存储端未返回 Content-Range：Range 未被接受（全文响应），
	// 用 Content-Length 兜底总大小，Partial 保持 false 让调用方回退 200。
	if info.Total == 0 && result.ContentLength >= 0 {
		info.Total = result.ContentLength
		info.Start = 0
		info.End = result.ContentLength - 1
	}
	return result.Body, info, nil
}

func (s *OSSStorage) Delete(ctx context.Context, objectKey string) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &oss.DeleteObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(objectKey)}); err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func (s *OSSStorage) GetPresignedURL(ctx context.Context, objectKey string, expirySeconds int64) (string, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return "", err
	}
	if expirySeconds <= 0 {
		return "", errors.New("expiry must be positive")
	}
	result, err := s.client.Presign(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(s.bucket), Key: oss.Ptr(objectKey)}, func(options *oss.PresignOptions) {
		options.Expires = time.Duration(expirySeconds) * time.Second
	})
	if err != nil {
		return "", fmt.Errorf("presign object: %w", err)
	}
	return result.URL, nil
}
