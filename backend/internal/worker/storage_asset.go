package worker

import (
	"context"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/storage"
)

type AssetStorageLookup interface {
	ObjectStorage(ctx context.Context, assetID string) (string, uuid.UUID, error)
}
type StorageResolver interface {
	Engine(ctx context.Context, id uuid.UUID) (storage.StorageEngine, error)
}

func resolveAssetStorage(ctx context.Context, assets AssetObjectLookup, resolver StorageResolver, assetID string) (string, storage.StorageEngine, error) {
	key, err := assets.ObjectKey(ctx, assetID)
	if err != nil {
		return "", nil, err
	}
	if lookup, ok := assets.(AssetStorageLookup); ok && resolver != nil {
		key, configID, err := lookup.ObjectStorage(ctx, assetID)
		if err != nil {
			return "", nil, err
		}
		engine, err := resolver.Engine(ctx, configID)
		if err != nil {
			return "", nil, err
		}
		return key, engine, nil
	}
	return key, nil, nil
}
