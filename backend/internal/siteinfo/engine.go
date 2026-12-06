package siteinfo

import (
	"bytes"
	"context"
	"io"
	"sync"

	"github.com/rpicx-open/backend/internal/storage"
)

// EngineFileStore 把通用存储引擎适配为公示图片的文件存储。
// 对象键带 site/ 前缀（随机文件名），与用户资产路径隔离。
type EngineFileStore struct {
	engine storage.StorageEngine
}

func NewEngineFileStore(engine storage.StorageEngine) *EngineFileStore {
	return &EngineFileStore{engine: engine}
}

func (s *EngineFileStore) Put(ctx context.Context, key string, data []byte, contentType string) error {
	return s.engine.Upload(ctx, key, bytes.NewReader(data), storage.ObjectMetadata{ContentType: contentType, Size: int64(len(data))})
}

func (s *EngineFileStore) Get(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.engine.Download(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (s *EngineFileStore) Delete(ctx context.Context, key string) error {
	return s.engine.Delete(ctx, key)
}

// MemoryFileStore 供单元测试使用。
type MemoryFileStore struct {
	mu    sync.RWMutex
	items map[string][]byte
}

func NewMemoryFileStore() *MemoryFileStore {
	return &MemoryFileStore{items: map[string][]byte{}}
}

func (s *MemoryFileStore) Put(_ context.Context, key string, data []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	s.items[key] = cp
	return nil
}

func (s *MemoryFileStore) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, ok := s.items[key]
	if !ok {
		return nil, ErrNotFound
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, nil
}

func (s *MemoryFileStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, key)
	return nil
}

// Count 返回当前存储的对象数（测试断言"原图不保留"用）。
func (s *MemoryFileStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}
