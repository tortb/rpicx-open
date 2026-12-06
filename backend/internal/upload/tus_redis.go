package upload

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisTusStateStore struct {
	client *redis.Client
	prefix string
}

func NewRedisTusStateStore(client *redis.Client, prefix string) (*RedisTusStateStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	if prefix == "" {
		prefix = "rpicx:tus:"
	}
	return &RedisTusStateStore{client: client, prefix: prefix}, nil
}
func (s *RedisTusStateStore) key(id string) string { return s.prefix + id }
func (s *RedisTusStateStore) Create(ctx context.Context, session TusSession) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, s.key(session.ID), data, time.Until(session.ExpiresAt)).Err()
}
func (s *RedisTusStateStore) Get(ctx context.Context, id string) (TusSession, error) {
	data, err := s.client.Get(ctx, s.key(id)).Bytes()
	if err != nil {
		return TusSession{}, ErrUploadNotFound
	}
	var session TusSession
	if err := json.Unmarshal(data, &session); err != nil {
		return TusSession{}, errors.New("decode tus session")
	}
	return session, nil
}
func (s *RedisTusStateStore) UpdateOffset(ctx context.Context, id string, expected, next int64) error {
	key := s.key(id)
	for i := 0; i < 3; i++ {
		err := s.client.Watch(ctx, func(tx *redis.Tx) error {
			data, err := tx.Get(ctx, key).Bytes()
			if err != nil {
				return ErrUploadNotFound
			}
			var session TusSession
			if err := json.Unmarshal(data, &session); err != nil {
				return err
			}
			if session.Offset != expected {
				return ErrOffsetMismatch
			}
			session.Offset = next
			updated, err := json.Marshal(session)
			if err != nil {
				return err
			}
			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, key, updated, time.Until(session.ExpiresAt))
				return nil
			})
			return err
		}, key)
		if err == nil {
			return nil
		}
		if errors.Is(err, redis.TxFailedErr) {
			continue
		}
		return err
	}
	return redis.TxFailedErr
}
func (s *RedisTusStateStore) Delete(ctx context.Context, id string) error {
	return s.client.Del(ctx, s.key(id)).Err()
}

type FileTusChunkStore struct{ directory string }

func NewFileTusChunkStore(directory string) (*FileTusChunkStore, error) {
	if directory == "" {
		return nil, errors.New("chunk directory is required")
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return nil, err
	}
	return &FileTusChunkStore{directory: directory}, nil
}
func (s *FileTusChunkStore) path(id string) string { return filepath.Join(s.directory, id+".part") }
func (s *FileTusChunkStore) Append(ctx context.Context, id string, offset int64, content io.Reader) error {
	if offset < 0 {
		return ErrOffsetMismatch
	}
	path := s.path(id)
	info, err := os.Stat(path)
	if os.IsNotExist(err) && offset == 0 {
		info = nil
	} else if err != nil {
		return err
	}
	if info != nil && info.Size() != offset {
		return ErrOffsetMismatch
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := copyTusWithContext(ctx, file, content); err != nil {
		return err
	}
	return file.Sync()
}
func (s *FileTusChunkStore) Reader(_ context.Context, id string) (io.ReadCloser, error) {
	return os.Open(s.path(id))
}
func (s *FileTusChunkStore) Delete(_ context.Context, id string) error {
	err := os.Remove(s.path(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// CleanupOlderThan 删除目录中超过 ttl 未写入的分片文件（会话已过期/中断的残留）。
// 返回被删除的文件数。幂等，供后台定时任务调用。
func (s *FileTusChunkStore) CleanupOlderThan(ttl time.Duration) (int, error) {
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	cutoff := time.Now().Add(-ttl)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".part") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.Remove(filepath.Join(s.directory, entry.Name())); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}

func copyTusWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
