package storage

import (
	"context"
	"testing"
)

func TestStorageImplementations(t *testing.T) {
	var _ ConnectionTester = (*LocalStorage)(nil)
	_ = context.Background()
}
