package worker

import (
	"context"
	"errors"

	"github.com/rpicx-open/backend/internal/queue"
)

type VideoTaskHandler struct {
	worker   *VideoWorker
	assets   AssetObjectLookup
	resolver StorageResolver
}

func NewVideoTaskHandler(videoWorker *VideoWorker, assets AssetObjectLookup, resolver ...StorageResolver) (*VideoTaskHandler, error) {
	if videoWorker == nil || assets == nil {
		return nil, errors.New("video task dependencies are required")
	}
	var r StorageResolver
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &VideoTaskHandler{worker: videoWorker, assets: assets, resolver: r}, nil
}
func (h *VideoTaskHandler) Handle(ctx context.Context, payload queue.AssetPayload) error {
	objectKey, engine, err := resolveAssetStorage(ctx, h.assets, h.resolver, payload.AssetID)
	if err != nil {
		return err
	}
	// H1 修复：见 image_task.go 同款说明——按任务浅拷贝替换 storage，
	// 不写单例字段，避免并发任务在他人桶上读写对象。
	worker := *h.worker
	if engine != nil {
		worker.storage = engine
	}
	return worker.Process(ctx, payload, objectKey)
}
