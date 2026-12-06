package storage

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

type ConfigLoader interface {
	LoadStorageConfig(ctx context.Context, id uuid.UUID) (model.StorageConfig, error)
	DefaultStorageConfig(ctx context.Context) (model.StorageConfig, error)
}
type Router struct {
	factory *Factory
	loader  ConfigLoader
	mu      sync.RWMutex
	engines map[uuid.UUID]StorageEngine
}

func NewRouter(factory *Factory, loader ConfigLoader) (*Router, error) {
	if factory == nil || loader == nil {
		return nil, errors.New("storage router dependencies are required")
	}
	return &Router{factory: factory, loader: loader, engines: map[uuid.UUID]StorageEngine{}}, nil
}
func (r *Router) Engine(ctx context.Context, id uuid.UUID) (StorageEngine, error) {
	r.mu.RLock()
	engine := r.engines[id]
	r.mu.RUnlock()
	if engine != nil {
		return engine, nil
	}
	config, err := r.loader.LoadStorageConfig(ctx, id)
	if err != nil {
		return nil, err
	}
	engine, err = r.factory.Build(ctx, config)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.engines[id] = engine
	r.mu.Unlock()
	return engine, nil
}
func (r *Router) Default(ctx context.Context) (uuid.UUID, StorageEngine, error) {
	config, err := r.loader.DefaultStorageConfig(ctx)
	if err != nil {
		return uuid.Nil, nil, err
	}
	engine, err := r.Engine(ctx, config.ID)
	return config.ID, engine, err
}

// DefaultConfig 返回默认存储配置（含 CDNDomain 等完整信息）。
func (r *Router) DefaultConfig(ctx context.Context) (model.StorageConfig, error) {
	return r.loader.DefaultStorageConfig(ctx)
}

// DefaultProvider 返回默认存储的完整 Provider 与配置。
// 项目直传/列举/下载需要 ListObjects/HeadObject 等能力，StorageEngine 接口不包含，
// 因此这里用同一个 Factory 解密凭证后构建 ObjectStorageProvider。
func (r *Router) DefaultProvider(ctx context.Context) (ObjectStorageProvider, model.StorageConfig, error) {
	config, err := r.loader.DefaultStorageConfig(ctx)
	if err != nil {
		return nil, model.StorageConfig{}, err
	}
	credentials, err := r.factory.decryptCredentials(config)
	if err != nil {
		return nil, config, err
	}
	provider, err := NewProvider(ctx, ProviderConfig{
		Provider:    config.Driver,
		Endpoint:    config.Endpoint,
		Bucket:      config.Bucket,
		Region:      config.Region,
		BasePath:    config.BasePath,
		Credentials: credentials,
	})
	return provider, config, err
}
func (r *Router) Invalidate(id uuid.UUID) { r.mu.Lock(); delete(r.engines, id); r.mu.Unlock() }

// CDNDomain returns the CDN domain for a storage config, or empty if not configured.
func (r *Router) CDNDomain(ctx context.Context, id uuid.UUID) (string, error) {
	config, err := r.loader.LoadStorageConfig(ctx, id)
	if err != nil {
		return "", err
	}
	return config.CDNDomain, nil
}

// OwnerType 开源版只有管理员配置的平台存储，恒返回 platform。
func (r *Router) OwnerType(ctx context.Context, id uuid.UUID) (string, error) {
	return "platform", nil
}

// ServedCDN 返回管理员配置的公开访问域名。开源版只有管理员配置的平台存储，
// 所有对象都经过审核闸门，因此与 CDNDomain 等价。
func (r *Router) ServedCDN(ctx context.Context, id uuid.UUID) (string, error) {
	return r.CDNDomain(ctx, id)
}

type RouterEngine struct{ router *Router }

func NewRouterEngine(router *Router) (*RouterEngine, error) {
	if router == nil {
		return nil, errors.New("storage router is required")
	}
	return &RouterEngine{router: router}, nil
}
func (e *RouterEngine) defaultEngine(ctx context.Context) (StorageEngine, error) {
	_, engine, err := e.router.Default(ctx)
	return engine, err
}
func (e *RouterEngine) Upload(ctx context.Context, key string, content io.Reader, metadata ObjectMetadata) error {
	engine, err := e.defaultEngine(ctx)
	if err != nil {
		return err
	}
	return engine.Upload(ctx, key, content, metadata)
}
func (e *RouterEngine) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	engine, err := e.defaultEngine(ctx)
	if err != nil {
		return nil, err
	}
	return engine.Download(ctx, key)
}
func (e *RouterEngine) Delete(ctx context.Context, key string) error {
	engine, err := e.defaultEngine(ctx)
	if err != nil {
		return err
	}
	return engine.Delete(ctx, key)
}
func (e *RouterEngine) GetPresignedURL(ctx context.Context, key string, expiry int64) (string, error) {
	engine, err := e.defaultEngine(ctx)
	if err != nil {
		return "", err
	}
	return engine.GetPresignedURL(ctx, key, expiry)
}

// DefaultConfigID 返回当前默认存储配置 ID（上传时用于记录 asset 归属的存储节点）。
func (e *RouterEngine) DefaultConfigID(ctx context.Context) (uuid.UUID, error) {
	id, _, err := e.router.Default(ctx)
	return id, err
}
