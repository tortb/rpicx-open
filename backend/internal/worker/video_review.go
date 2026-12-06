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

type VideoReviewWorker struct {
	storage        storage.StorageEngine
	provider       *moderation.Service
	reviewer       *moderation.FrameModerator
	assets         ModerationAssetLookup
	resolver       StorageResolver
	fsm            *service.ModerationFSM
	ocr            moderation.OCRProvider
	matcher        *moderation.SensitiveMatcher
	interval       int
	onAssetBlocked func(ctx context.Context, assetID, fileName, reason string) error
}

func NewVideoReviewWorker(engine storage.StorageEngine, provider *moderation.Service, reviewer *moderation.FrameModerator, assets ModerationAssetLookup, fsm *service.ModerationFSM, ocr moderation.OCRProvider, matcher *moderation.SensitiveMatcher, interval int, resolver ...StorageResolver) (*VideoReviewWorker, error) {
	if engine == nil || provider == nil || assets == nil || fsm == nil {
		return nil, errors.New("video review dependencies are required")
	}
	if interval <= 0 {
		interval = 5
	}
	var r StorageResolver
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &VideoReviewWorker{storage: engine, provider: provider, reviewer: reviewer, assets: assets, resolver: r, fsm: fsm, ocr: ocr, matcher: matcher, interval: interval}, nil
}

// SetOnAssetBlocked 设置资产封禁后的回调（如发送邮件通知）。
func (w *VideoReviewWorker) SetOnAssetBlocked(fn func(ctx context.Context, assetID, fileName, reason string) error) {
	w.onAssetBlocked = fn
}
func (w *VideoReviewWorker) Process(ctx context.Context, payload queue.AssetPayload) error {
	// H1 修复：见 moderation_task.go 同款说明——用任务私有的浅拷贝承载 per-task engine，
	// 不写单例字段，避免并发审核/送审落在别人的桶上。
	task := *w
	w = &task
	key, _, err := w.assets.ObjectKeyAndMIME(ctx, payload.AssetID)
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
		_ = mime
	}
	id, err := uuid.Parse(payload.AssetID)
	if err != nil {
		return err
	}
	var result moderation.Result
	// 优先使用阿里云异步视频审核（通过 URL 提交），避免本地截帧
	if w.provider.SupportsVideoURL() {
		url, urlErr := w.storage.GetPresignedURL(ctx, key, 3600)
		if urlErr != nil {
			return urlErr
		}
		// dataID 使用资产 ID，回调/查询结果时可通过 dataId 关联到具体资产
		result, err = w.provider.VideoURLClassify(ctx, url, payload.AssetID)
	} else {
		// 本地截帧审核（ONNX 等本地 provider）
		reader, dlErr := w.storage.Download(ctx, key)
		if dlErr != nil {
			return dlErr
		}
		if w.ocr != nil && w.matcher != nil {
			result, err = w.reviewer.ReviewWithOCR(ctx, reader, w.interval, w.ocr, w.matcher)
		} else {
			result, err = w.reviewer.Review(ctx, reader, w.interval)
		}
		reader.Close()
	}
	if err != nil {
		return fmt.Errorf("review video: %w", err)
	}
	target := service.ModerationPending
	if result.Decision == moderation.DecisionApproved {
		target = service.ModerationApproved
	}
	if result.Decision == moderation.DecisionBlocked {
		target = service.ModerationBlocked
	}
	if err := w.fsm.Transition(ctx, id, target, result.Provider, fmt.Sprintf("labels=%v confidence=%.4f", result.Labels, result.Confidence)); err != nil {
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
