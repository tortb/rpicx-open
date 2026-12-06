package worker

import (
	"context"
	"errors"

	"github.com/rpicx-open/backend/internal/queue"
)

type AssetObjectLookup interface {
	ObjectKey(ctx context.Context, assetID string) (string, error)
}

type ImageTaskHandler struct {
	worker   *ImageWorker
	assets   AssetObjectLookup
	resolver StorageResolver
}

func NewImageTaskHandler(worker *ImageWorker, assets AssetObjectLookup, resolver ...StorageResolver) (*ImageTaskHandler, error) {
	if worker == nil || assets == nil {
		return nil, errors.New("image task dependencies are required")
	}
	var r StorageResolver
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &ImageTaskHandler{worker: worker, assets: assets, resolver: r}, nil
}
func (h *ImageTaskHandler) Handle(ctx context.Context, payload queue.AssetPayload) error {
	objectKey, engine, err := resolveAssetStorage(ctx, h.assets, h.resolver, payload.AssetID)
	if err != nil {
		return err
	}
	// H1 修复：绝不写单例 worker 的 storage 字段。asynq 并发度为 10（queue/asynq.go），
	// 并发的两个任务互相覆盖该字段会让任务 A 在任务 B 的存储节点/用户桶上读写对象，
	// 构成跨租户对象读写，且 defer 归还会把 engine 永久置成别人的值。
	// 依赖字段均为并发安全的指针/接口，故按任务派生浅拷贝，只替换 storage。
	worker := *h.worker
	if engine != nil {
		worker.storage = engine
	}
	return worker.Process(ctx, payload, objectKey)
}
