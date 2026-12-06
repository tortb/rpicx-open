package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

func TestFactoryRejectsUnsupportedDriver(t *testing.T) {
	key := make([]byte, 32)
	enc, _ := security.NewEncrypter(key)
	factory, _ := NewFactory(enc)
	id := uuid.New()
	credentials, _ := security.EncryptCredentials(enc, id.String(), map[string]string{})
	_, err := factory.Build(context.Background(), model.StorageConfig{ID: id, Driver: "unknown", Credentials: credentials})
	if err == nil {
		t.Fatal("expected unsupported driver error")
	}
}
func TestFactoryBuildsLocalStorage(t *testing.T) {
	key := make([]byte, 32)
	enc, _ := security.NewEncrypter(key)
	factory, _ := NewFactory(enc)
	id := uuid.New()
	credentials, _ := security.EncryptCredentials(enc, id.String(), map[string]string{})
	engine, err := factory.Build(context.Background(), model.StorageConfig{ID: id, Driver: "local", Endpoint: t.TempDir(), Credentials: credentials})
	if err != nil || engine == nil {
		t.Fatalf("engine=%v err=%v", engine, err)
	}
}
