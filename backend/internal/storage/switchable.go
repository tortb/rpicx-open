package storage

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/google/uuid"
)

type SwitchableEngine struct {
	mu     sync.RWMutex
	engine StorageEngine
}

func NewSwitchableEngine(engine StorageEngine) (*SwitchableEngine, error) {
	if engine == nil {
		return nil, errors.New("storage engine is required")
	}
	return &SwitchableEngine{engine: engine}, nil
}
func (s *SwitchableEngine) Set(engine StorageEngine) error {
	if engine == nil {
		return errors.New("storage engine is required")
	}
	s.mu.Lock()
	s.engine = engine
	s.mu.Unlock()
	return nil
}
func (s *SwitchableEngine) get() StorageEngine { s.mu.RLock(); defer s.mu.RUnlock(); return s.engine }
func (s *SwitchableEngine) Upload(ctx context.Context, key string, content io.Reader, metadata ObjectMetadata) error {
	return s.get().Upload(ctx, key, content, metadata)
}
func (s *SwitchableEngine) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.get().Download(ctx, key)
}
func (s *SwitchableEngine) Delete(ctx context.Context, key string) error {
	return s.get().Delete(ctx, key)
}
func (s *SwitchableEngine) GetPresignedURL(ctx context.Context, key string, expiry int64) (string, error) {
	return s.get().GetPresignedURL(ctx, key, expiry)
}

// DefaultConfigID 返回当前默认存储配置 ID（转发给内部引擎，如 RouterEngine）。
// 内部引擎不支持时返回错误，调用方应回退到初始化时的配置 ID。
func (s *SwitchableEngine) DefaultConfigID(ctx context.Context) (uuid.UUID, error) {
	if p, ok := s.get().(interface {
		DefaultConfigID(context.Context) (uuid.UUID, error)
	}); ok {
		return p.DefaultConfigID(ctx)
	}
	return uuid.Nil, errors.New("engine does not expose default config id")
}
