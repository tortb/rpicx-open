package worker

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/queue"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
)

type ModerationAssetLookup interface {
	ObjectKeyAndMIME(ctx context.Context, assetID string) (string, string, error)
}
type ModerationStorageLookup interface {
	ObjectStorageAndMIME(ctx context.Context, assetID string) (string, uuid.UUID, string, error)
}
type ModerationWorker struct {
	storage        storage.StorageEngine
	provider       *moderation.Service
	assets         ModerationAssetLookup
	resolver       StorageResolver
	fsm            *service.ModerationFSM
	onAssetBlocked func(ctx context.Context, assetID, fileName, reason string) error
}

func NewModerationWorker(engine storage.StorageEngine, provider *moderation.Service, assets ModerationAssetLookup, fsm *service.ModerationFSM, resolver ...StorageResolver) (*ModerationWorker, error) {
	if engine == nil || provider == nil || assets == nil || fsm == nil {
		return nil, errors.New("moderation worker dependencies are required")
	}
	var r StorageResolver
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &ModerationWorker{storage: engine, provider: provider, assets: assets, resolver: r, fsm: fsm}, nil
}

// SetOnAssetBlocked 设置资产封禁后的回调（如发送邮件通知）。
func (w *ModerationWorker) SetOnAssetBlocked(fn func(ctx context.Context, assetID, fileName, reason string) error) {
	w.onAssetBlocked = fn
}
func (w *ModerationWorker) Process(ctx context.Context, payload queue.AssetPayload) error {
	// H1 修复：本函数原本把解析出的 engine 写进单例 w.storage 再 defer 归还。
	// asynq 并发处理任务时这会让审核读取「别人的桶」，且归还顺序错乱后单例被永久污染
	// （违规内容可能被送去错误的桶/或审核看到错误对象）。改为任务私有的浅拷贝。
	task := *w
	w = &task
	key, contentType, err := w.assets.ObjectKeyAndMIME(ctx, payload.AssetID)
	if err != nil {
		return err
	}
	if lookup, ok := w.assets.(ModerationStorageLookup); ok && w.resolver != nil {
		var configID uuid.UUID
		var mime string
		var lookupErr error
		key, configID, mime, lookupErr = lookup.ObjectStorageAndMIME(ctx, payload.AssetID)
		if lookupErr != nil {
			return lookupErr
		}
		engine, resolveErr := w.resolver.Engine(ctx, configID)
		if resolveErr != nil {
			return resolveErr
		}
		w.storage = engine
		contentType = mime
	}
	reader, err := w.storage.Download(ctx, key)
	if err != nil {
		return err
	}
	defer reader.Close()
	var result moderation.Result
	// 阿里云 green 等仅支持 URL 输入的提供方：优先用预签名 URL 审核
	if w.provider.SupportsURL() {
		url, urlErr := w.storage.GetPresignedURL(ctx, key, 3600)
		if urlErr != nil {
			return urlErr
		}
		// dataID 使用资产 ID，回调/查询结果时可通过 dataId 关联到具体资产
		result, err = w.provider.URLClassify(ctx, url, payload.AssetID)
	} else {
		result, err = w.provider.Classify(ctx, reader, contentType)
	}
	if err != nil {
		return fmt.Errorf("classify asset: %w", err)
	}
	assetID, err := uuid.Parse(payload.AssetID)
	if err != nil {
		return err
	}
	target := service.ModerationPending
	switch result.Decision {
	case moderation.DecisionApproved:
		target = service.ModerationApproved
	case moderation.DecisionBlocked:
		target = service.ModerationBlocked
	}
	if err := w.fsm.Transition(ctx, assetID, target, result.Provider, fmt.Sprintf("labels=%v confidence=%.4f", result.Labels, result.Confidence)); err != nil {
		return err
	}
	if target == service.ModerationBlocked && w.onAssetBlocked != nil {
		go func() {
			defer func() { _ = recover() }()
			// 封禁回调（通知 + CDN purge）为尽力而为：失败必须留痕，否则缓存刷新失败会被静默吞掉
			if err := w.onAssetBlocked(context.Background(), payload.AssetID, "", fmt.Sprintf("labels=%v", result.Labels)); err != nil {
				log.Printf("asset blocked callback failed for %s: %v", payload.AssetID, err)
			}
		}()
	}
	return nil
}
