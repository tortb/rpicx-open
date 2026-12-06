package storage

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type loaderFake struct {
	configs map[uuid.UUID]model.StorageConfig
	def     model.StorageConfig
}

func (l *loaderFake) LoadStorageConfig(ctx context.Context, id uuid.UUID) (model.StorageConfig, error) {
	return l.configs[id], nil
}

func (l *loaderFake) DefaultStorageConfig(ctx context.Context) (model.StorageConfig, error) {
	return l.def, nil
}

func newFakeRouter(t *testing.T, configs map[uuid.UUID]model.StorageConfig, def model.StorageConfig) *Router {
	t.Helper()
	encrypter, err := security.NewEncrypter(bytes.Repeat([]byte{11}, 32))
	if err != nil {
		t.Fatal(err)
	}
	factory, err := NewFactory(encrypter)
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(factory, &loaderFake{configs: configs, def: def})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func TestServedCDNReturnsConfiguredDomain(t *testing.T) {
	platformID := uuid.New()
	configs := map[uuid.UUID]model.StorageConfig{
		platformID: {ID: platformID, CDNDomain: "cdn.platform.example"},
	}
	router := newFakeRouter(t, configs, configs[platformID])
	ctx := context.Background()
	if domain, err := router.ServedCDN(ctx, platformID); err != nil || domain != "cdn.platform.example" {
		t.Fatalf("platform CDN should be returned: %q %v", domain, err)
	}
	if ownerType, err := router.OwnerType(ctx, platformID); err != nil || ownerType != "platform" {
		t.Fatalf("owner type = %q %v", ownerType, err)
	}
}
