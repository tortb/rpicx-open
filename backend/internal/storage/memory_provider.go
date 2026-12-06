package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryProvider 基于内存的对象存储 Provider：用于单元测试与本地开发，
// 无需真实 COS/S3/OSS 凭证即可验证 Provider 接口与上传/签名流程。
type MemoryProvider struct {
	mu      sync.Mutex
	objects map[string]memoryObject
}

type memoryObject struct {
	content     []byte
	contentType string
	modified    time.Time
}

// NewMemoryProvider 创建内存 Provider。
func NewMemoryProvider() *MemoryProvider {
	return &MemoryProvider{objects: map[string]memoryObject{}}
}

var _ ObjectStorageProvider = (*MemoryProvider)(nil)

func (m *MemoryProvider) TestConnection(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (m *MemoryProvider) PutObject(ctx context.Context, req PutObjectRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if req.Content == nil {
		return errors.New("content is required")
	}
	data, err := io.ReadAll(req.Content)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[req.Key] = memoryObject{content: data, contentType: req.ContentType, modified: time.Now()}
	return nil
}

func (m *MemoryProvider) DeleteObject(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func (m *MemoryProvider) HeadObject(ctx context.Context, key string) (*ObjectInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	return &ObjectInfo{Key: key, Size: int64(len(obj.content)), ContentType: obj.contentType, LastModified: obj.modified}, nil
}

func (m *MemoryProvider) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	return io.NopCloser(bytes.NewReader(obj.content)), nil
}

func (m *MemoryProvider) ListObjects(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var items []ObjectInfo
	for key, obj := range m.objects {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		items = append(items, ObjectInfo{Key: key, Size: int64(len(obj.content)), ContentType: obj.contentType, LastModified: obj.modified})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	return items, nil
}

func (m *MemoryProvider) CreatePresignedUploadURL(ctx context.Context, key, contentType string, _ int64, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	headers := map[string]string{}
	if contentType != "" {
		headers["Content-Type"] = contentType
	}
	// 内存模式：返回模拟的签名 URL（scheme + 路径编码 key）。
	u := &url.URL{Scheme: "https", Host: "memory.local", Path: "/upload/" + key}
	return &PresignedURL{URL: u.String(), Method: "PUT", Headers: headers, ExpiresAt: time.Now().Add(expires)}, nil
}

func (m *MemoryProvider) CreatePresignedDownloadURL(ctx context.Context, key string, expires time.Duration) (*PresignedURL, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, err
	}
	u := &url.URL{Scheme: "https", Host: "memory.local", Path: "/download/" + key}
	return &PresignedURL{URL: u.String(), Method: "GET", ExpiresAt: time.Now().Add(expires)}, nil
}
