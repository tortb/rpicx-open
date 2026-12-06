package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalidObjectKey = errors.New("invalid object key")

type LocalStorage struct {
	rootDir string
	baseURL string
}

func NewLocalStorage(rootDir, baseURL string) (*LocalStorage, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, errors.New("root directory is required")
	}
	root, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root directory: %w", err)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("create root directory: %w", err)
	}
	return &LocalStorage{rootDir: root, baseURL: strings.TrimRight(baseURL, "/")}, nil
}

func (s *LocalStorage) Upload(ctx context.Context, objectKey string, content io.Reader, metadata ObjectMetadata) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.objectPath(objectKey)
	if err != nil {
		return err
	}
	if content == nil {
		return errors.New("content is required")
	}
	if metadata.Size < -1 {
		return errors.New("size must be non-negative or -1")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create object directory: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return fmt.Errorf("create temporary object: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := copyWithContext(ctx, tmp, content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary object: %w", err)
	}
	if err := os.Chmod(tmpName, 0o640); err != nil {
		return fmt.Errorf("set object permissions: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("commit object: %w", err)
	}
	return nil
}

func (s *LocalStorage) Download(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.objectPath(objectKey)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (s *LocalStorage) Delete(ctx context.Context, objectKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.objectPath(objectKey)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return nil
}

func (s *LocalStorage) GetPresignedURL(ctx context.Context, objectKey string, expirySeconds int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if expirySeconds <= 0 {
		return "", errors.New("expiry must be positive")
	}
	if _, err := s.objectPath(objectKey); err != nil {
		return "", err
	}
	encoded := url.PathEscape(strings.ReplaceAll(objectKey, "\\", "/"))
	if s.baseURL == "" {
		return "file://" + encoded, nil
	}
	return s.baseURL + "/" + encoded, nil
}

func (s *LocalStorage) objectPath(objectKey string) (string, error) {
	key := filepath.Clean(filepath.FromSlash(objectKey))
	if objectKey == "" || key == "." || filepath.IsAbs(filepath.FromSlash(objectKey)) || key == ".." || strings.HasPrefix(key, ".."+string(filepath.Separator)) {
		return "", ErrInvalidObjectKey
	}
	path := filepath.Join(s.rootDir, key)
	rel, err := filepath.Rel(s.rootDir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalidObjectKey
	}
	return path, nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return fmt.Errorf("write object: %w", err)
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("read object: %w", readErr)
		}
	}
}
