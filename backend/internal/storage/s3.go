package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type S3Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	UsePathStyle    bool
}

type S3Storage struct {
	client    *s3.Client
	presigner *s3.PresignClient
	bucket    string
}

func NewS3Storage(ctx context.Context, cfg S3Config) (*S3Storage, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, errors.New("bucket is required")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, errors.New("region is required")
	}
	if err := ValidateEndpointForProvider(ctx, "s3", cfg.Endpoint, cfg.Bucket); err != nil {
		return nil, fmt.Errorf("invalid s3 endpoint: %w", err)
	}
	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(cfg.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.SessionToken)),
	)
	if err != nil {
		return nil, fmt.Errorf("load S3 config: %w", err)
	}
	awsCfg.HTTPClient = &http.Client{Transport: guardedTransport()}
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = cfg.UsePathStyle
		if cfg.Endpoint != "" {
			options.BaseEndpoint = aws.String(cfg.Endpoint)
			// 旧实现经 HostnameImmutable=true 的 legacy resolver 解析自定义 endpoint：
			// host 不改写（bucket 只能进路径），等价于强制 path-style。改用受支持的
			// BaseEndpoint 后显式保持同一寻址方式，避免请求目标/签名路径变化。
			options.UsePathStyle = true
		}
	})
	return &S3Storage{client: client, presigner: s3.NewPresignClient(client), bucket: cfg.Bucket}, nil
}

func (s *S3Storage) Upload(ctx context.Context, objectKey string, content io.Reader, metadata ObjectMetadata) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}
	if content == nil {
		return errors.New("content is required")
	}
	input := &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(objectKey), Body: content}
	if metadata.ContentType != "" {
		input.ContentType = aws.String(metadata.ContentType)
	}
	if metadata.Size >= 0 {
		input.ContentLength = aws.Int64(metadata.Size)
	}
	_, err := s.client.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("put object: %w", err)
	}
	return nil
}

func (s *S3Storage) Download(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return nil, err
	}
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(objectKey)})
	if err != nil {
		return nil, fmt.Errorf("get object: %w", err)
	}
	return output.Body, nil
}

func (s *S3Storage) Delete(ctx context.Context, objectKey string) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(objectKey)}); err != nil {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

func (s *S3Storage) GetPresignedURL(ctx context.Context, objectKey string, expirySeconds int64) (string, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return "", err
	}
	if expirySeconds <= 0 {
		return "", errors.New("expiry must be positive")
	}
	request, err := s.presigner.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(objectKey)}, func(options *s3.PresignOptions) {
		options.Expires = time.Duration(expirySeconds) * time.Second
	})
	if err != nil {
		return "", fmt.Errorf("presign object: %w", err)
	}
	return request.URL, nil
}

func validateObjectKey(objectKey string) error {
	if objectKey == "" || strings.HasPrefix(objectKey, "/") || strings.Contains(objectKey, "\\") {
		return ErrInvalidObjectKey
	}
	parts := strings.Split(objectKey, "/")
	for _, part := range parts {
		if part == ".." || part == "" {
			return ErrInvalidObjectKey
		}
	}
	return nil
}
