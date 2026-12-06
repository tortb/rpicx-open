package storage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type Factory struct{ encrypter *security.Encrypter }

func NewFactory(encrypter *security.Encrypter) (*Factory, error) {
	if encrypter == nil {
		return nil, errors.New("storage factory encrypter is required")
	}
	return &Factory{encrypter: encrypter}, nil
}
func (f *Factory) Build(ctx context.Context, config model.StorageConfig) (StorageEngine, error) {
	if strings.EqualFold(config.Driver, "local") {
		return NewLocalStorage(config.Endpoint, "")
	}
	credentials, err := f.decryptCredentials(config)
	if err != nil {
		return nil, err
	}
	boolValue := func(key string) bool { value, _ := strconv.ParseBool(credentials[key]); return value }
	var engine StorageEngine
	switch strings.ToLower(config.Driver) {
	case "local":
		return NewLocalStorage(config.Endpoint, "")
	case "s3":
		engine, err = NewS3Storage(ctx, S3Config{Endpoint: config.Endpoint, Region: config.Region, Bucket: config.Bucket, AccessKeyID: credentials["access_key"], SecretAccessKey: credentials["secret_key"], SessionToken: credentials["session_token"], UsePathStyle: boolValue("use_path_style")})
	case "oss":
		engine, err = NewOSSStorage(ctx, OSSConfig{Endpoint: config.Endpoint, Region: config.Region, Bucket: config.Bucket, AccessKeyID: credentials["access_key"], AccessKeySecret: credentials["secret_key"], SecurityToken: credentials["security_token"]})
	default:
		return nil, errors.New("unsupported storage driver")
	}
	if err != nil {
		return nil, err
	}
	// 目录前缀在引擎层生效，与项目直传侧的 prefixProvider 同一口径：
	// asset 里存的 object key 不含前缀，读写都由这里补上，换桶/换前缀不会让既有记录指向错位置。
	if config.BasePath != "" {
		return &prefixedEngine{inner: engine, prefix: strings.Trim(config.BasePath, "/") + "/"}, nil
	}
	return engine, nil
}

// decryptCredentials 解密存储凭证。
//
// Spec 08 把用户自有存储并入 storage_configs 时，凭证信封是从 project_storages 原样继承的，
// 而历史 AAD 是 "project-storage:"+ID。两种 AAD 都尝试不是放宽校验：GCM 的附加数据不参与
// 解密、只参与认证标签校验，用错 AAD 只会认证失败，拿不到任何明文，也不存在降级到不校验的路径。
func (f *Factory) decryptCredentials(config model.StorageConfig) (map[string]string, error) {
	credentials, err := security.DecryptCredentials(f.encrypter, config.ID.String(), config.Credentials)
	if err == nil {
		return credentials, nil
	}
	if legacy, legacyErr := security.DecryptCredentials(f.encrypter, "project-storage:"+config.ID.String(), config.Credentials); legacyErr == nil {
		return legacy, nil
	}
	return nil, err
}

// prefixedEngine 给引擎加目录前缀（与 prefixProvider 对称，作用于 StorageEngine 接口）。
type prefixedEngine struct {
	inner  StorageEngine
	prefix string
}

func (p *prefixedEngine) key(objectKey string) string { return p.prefix + objectKey }
func (p *prefixedEngine) Upload(ctx context.Context, objectKey string, content io.Reader, metadata ObjectMetadata) error {
	return p.inner.Upload(ctx, p.key(objectKey), content, metadata)
}
func (p *prefixedEngine) Download(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	return p.inner.Download(ctx, p.key(objectKey))
}
func (p *prefixedEngine) Delete(ctx context.Context, objectKey string) error {
	return p.inner.Delete(ctx, p.key(objectKey))
}
func (p *prefixedEngine) GetPresignedURL(ctx context.Context, objectKey string, expirySeconds int64) (string, error) {
	return p.inner.GetPresignedURL(ctx, p.key(objectKey), expirySeconds)
}

func CredentialsJSON(values map[string]string) ([]byte, error) { return json.Marshal(values) }
