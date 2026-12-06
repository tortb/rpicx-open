package storage

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type ConnectionTester interface{ TestConnection(context.Context) error }

func (s *LocalStorage) TestConnection(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(s.rootDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("local storage root is not a directory")
	}
	return nil
}

func (s *S3Storage) TestConnection(ctx context.Context) error {
	_, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(s.bucket),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return fmt.Errorf("S3 connection test failed: %w", err)
	}
	return nil
}

func (s *OSSStorage) TestConnection(ctx context.Context) error {
	_, err := s.client.ListObjectsV2(ctx, &oss.ListObjectsV2Request{
		Bucket:  oss.Ptr(s.bucket),
		MaxKeys: 1,
	})
	if err != nil {
		return fmt.Errorf("OSS connection test failed: %w", err)
	}
	return nil
}
