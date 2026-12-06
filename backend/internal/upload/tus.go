package upload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUploadNotFound   = errors.New("upload not found")
	ErrOffsetMismatch   = errors.New("upload offset mismatch")
	ErrUploadComplete   = errors.New("upload already complete")
	ErrUploadIncomplete = errors.New("upload incomplete")
	// ErrInvalidUploadMetadata 表示客户端传入的 TUS 元数据不合法；与状态存储等
	// 内部错误区分开，避免后者被当作 400 回显给客户端（安全审查问题 18）。
	ErrInvalidUploadMetadata = errors.New("invalid upload metadata")
)

type TusSession struct {
	ID                string
	UserID            uuid.UUID
	Filename          string
	MediaType         string
	ClientBatchID     string // 实况照片配对批次（与 multipart 的 X-Client-Batch-ID 一致）
	ContentIdentifier string // 实况照片内容标识（iOS QuickTime content identifier）
	// StorageConfigID 创建会话时解析出的目标存储实体（Spec 08）。合并必须落在同一个存储，
	// 否则分片写进 A 桶而 asset 指向 B 节点，链接必然 404。旧会话无此字段 → 按默认存储处理。
	StorageConfigID string
	Size            int64
	Offset          int64
	ExpiresAt       time.Time
}

type TusStateStore interface {
	Create(ctx context.Context, session TusSession) error
	Get(ctx context.Context, id string) (TusSession, error)
	UpdateOffset(ctx context.Context, id string, expected, next int64) error
	Delete(ctx context.Context, id string) error
}

type TusChunkStore interface {
	Append(ctx context.Context, id string, offset int64, content io.Reader) error
	Reader(ctx context.Context, id string) (io.ReadCloser, error)
	Delete(ctx context.Context, id string) error
}

type countingReader struct {
	io.Reader
	n int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.n += int64(n)
	return n, err
}

type TusService struct {
	state  TusStateStore
	chunks TusChunkStore
	locks  *sessionLocks
}

// sessionLocks 按会话 ID 分发互斥锁：同一会话的“读偏移-追加-更新偏移”必须串行，
// 但不同会话之间不应互相排队（审查 M4：原全局锁让所有并发上传完全串行）。
type sessionLocks struct {
	mu    sync.Mutex
	locks map[string]*sessionLock
}

type sessionLock struct {
	mu   sync.Mutex
	refs int
}

func newSessionLocks() *sessionLocks {
	return &sessionLocks{locks: map[string]*sessionLock{}}
}

// lock 获取某会话的锁并返回解锁函数；引用计数归零时移除条目，避免 map 无界增长。
func (s *sessionLocks) lock(id string) func() {
	s.mu.Lock()
	l, ok := s.locks[id]
	if !ok {
		l = &sessionLock{}
		s.locks[id] = l
	}
	l.refs++
	s.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		s.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(s.locks, id)
		}
		s.mu.Unlock()
	}
}

func NewTusService(state TusStateStore, chunks TusChunkStore) (*TusService, error) {
	if state == nil || chunks == nil {
		return nil, errors.New("tus dependencies are required")
	}
	return &TusService{state: state, chunks: chunks, locks: newSessionLocks()}, nil
}

func (s *TusService) Init(ctx context.Context, userID uuid.UUID, filename, mediaType, clientBatchID, contentIdentifier string, size int64, ttl time.Duration, storageConfigID uuid.UUID) (TusSession, error) {
	if userID == uuid.Nil || filename == "" || size <= 0 {
		return TusSession{}, ErrInvalidUploadMetadata
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	session := TusSession{ID: uuid.NewString(), UserID: userID, Filename: filename, MediaType: mediaType, ClientBatchID: clientBatchID, ContentIdentifier: contentIdentifier, StorageConfigID: storageConfigID.String(), Size: size, ExpiresAt: time.Now().Add(ttl)}
	if err := s.state.Create(ctx, session); err != nil {
		return TusSession{}, err
	}
	return session, nil
}

func (s *TusService) UploadChunk(ctx context.Context, id string, userID uuid.UUID, offset int64, content io.Reader) (TusSession, error) {
	if content == nil {
		return TusSession{}, errors.New("chunk is required")
	}
	unlock := s.locks.lock(id)
	defer unlock()
	session, err := s.state.Get(ctx, id)
	if err != nil || session.UserID != userID {
		// 会话不存在/不属于当前用户：清理可能残留的分片文件（幂等）。
		_ = s.chunks.Delete(ctx, id)
		return TusSession{}, ErrUploadNotFound
	}
	if !session.ExpiresAt.After(time.Now()) {
		// 会话过期：分片不再可续传，删除残留的分片文件。
		_ = s.chunks.Delete(ctx, id)
		return TusSession{}, ErrUploadNotFound
	}
	if session.Offset != offset {
		return session, ErrOffsetMismatch
	}
	if session.Offset >= session.Size {
		return session, ErrUploadComplete
	}
	// P2 修复：写盘前必须按「剩余可写字节数」截断请求体。
	// 原实现先无条件 Append、之后才判 next > session.Size，
	// 于是声明 Upload-Length: 1 的会话可用单个大请求体把任意字节写进分片目录，
	// 且超限部分既不回收也不计入配额 —— 认证用户可稳定耗尽服务器磁盘。
	remaining := session.Size - session.Offset
	if remaining <= 0 {
		return session, ErrUploadComplete
	}
	// 多读 1 字节：用于识别「客户端传了超过声明长度」的请求，而不是静默截断。
	counted := &countingReader{Reader: io.LimitReader(content, remaining+1)}
	if err := s.chunks.Append(ctx, id, offset, counted); err != nil {
		return TusSession{}, fmt.Errorf("append chunk: %w", err)
	}
	next := offset + counted.n
	if next > session.Size {
		// 越界：回收已落盘分片，避免留下无人认领的占用。
		_ = s.chunks.Delete(ctx, id)
		return TusSession{}, ErrFileTooLarge
	}
	if err := s.state.UpdateOffset(ctx, id, offset, next); err != nil {
		return TusSession{}, err
	}
	session.Offset = next
	return session, nil
}

func (s *TusService) Merge(ctx context.Context, id string, userID uuid.UUID, finalize func(context.Context, TusSession, io.Reader) error) error {
	unlock := s.locks.lock(id)
	defer unlock()
	session, err := s.state.Get(ctx, id)
	if err != nil || session.UserID != userID {
		// 会话不存在（含已过期被 TTL 清理）：清理残留分片文件，前端据此
		// 清除断点并重开新会话，而不是永久 409。
		_ = s.chunks.Delete(ctx, id)
		return ErrUploadNotFound
	}
	if session.Offset != session.Size {
		return fmt.Errorf("%w: %d/%d", ErrUploadIncomplete, session.Offset, session.Size)
	}
	reader, err := s.chunks.Reader(ctx, id)
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := finalize(ctx, session, reader); err != nil {
		return err
	}
	return s.chunks.Delete(ctx, id)
}

type MemoryTusStore struct {
	mu       sync.Mutex
	sessions map[string]TusSession
	chunks   map[string][]byte
}

func NewMemoryTusStore() *MemoryTusStore {
	return &MemoryTusStore{sessions: map[string]TusSession{}, chunks: map[string][]byte{}}
}
func (m *MemoryTusStore) Create(_ context.Context, session TusSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = session
	return nil
}
func (m *MemoryTusStore) Get(_ context.Context, id string) (TusSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return TusSession{}, ErrUploadNotFound
	}
	return s, nil
}
func (m *MemoryTusStore) UpdateOffset(_ context.Context, id string, expected, next int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return ErrUploadNotFound
	}
	if s.Offset != expected {
		return ErrOffsetMismatch
	}
	s.Offset = next
	m.sessions[id] = s
	return nil
}
func (m *MemoryTusStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
	delete(m.chunks, id)
	return nil
}
func (m *MemoryTusStore) Append(_ context.Context, id string, offset int64, content io.Reader) error {
	data, err := io.ReadAll(content)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return ErrUploadNotFound
	}
	if int64(len(m.chunks[id])) != offset {
		return ErrOffsetMismatch
	}
	m.chunks[id] = append(m.chunks[id], data...)
	return nil
}
func (m *MemoryTusStore) Reader(_ context.Context, id string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.chunks[id]
	if !ok {
		return nil, ErrUploadNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}
