package worker

import (
	"context"
	"errors"
	"log"
	"time"

	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// TrashCleanupWorker permanently deletes soft-deleted assets older than 30 days.
// It first removes the underlying storage objects (original + derived variants)
// via the storage router, then hard-deletes the DB records. Processes up to 100
// assets per run to avoid long-running transactions.
type TrashCleanupWorker struct {
	db       *gorm.DB
	resolver StorageResolver
}

func NewTrashCleanupWorker(db *gorm.DB, resolver ...StorageResolver) (*TrashCleanupWorker, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	var r StorageResolver
	if len(resolver) > 0 {
		r = resolver[0]
	}
	return &TrashCleanupWorker{db: db, resolver: r}, nil
}

// DerivedObjects lists the derived variants produced by the image/video
// workers under the <objectKey>.derived/ prefix. Exported so the API handler
// (empty-trash) can remove the same set of objects.
var DerivedObjects = []string{
	"thumb.jpg", "image.webp", "image.avif", // image worker
	"cover.jpg", "preview.webp", "faststart.mp4", // video worker
	"index.m3u8", // HLS playlist (segments are best-effort)
}

// objectStillReferenced 判断物理对象是否仍被其他 asset 行引用：
// SHA256 去重让多个 asset 共享同一对象，删除必须等最后一个引用消失（审查 M2）。
// 查询出错时按“仍被引用”处理，宁可留下孤儿对象也不误删。
func (w *TrashCleanupWorker) objectStillReferenced(ctx context.Context, asset model.Asset) bool {
	var refs int64
	err := w.db.WithContext(ctx).Unscoped().Model(&model.Asset{}).
		Where("object_key = ? AND storage_config_id = ?", asset.ObjectKey, asset.StorageConfigID).
		Count(&refs).Error
	return err != nil || refs > 0
}

func (w *TrashCleanupWorker) Run(ctx context.Context) error {
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	var assets []model.Asset
	if err := w.db.WithContext(ctx).
		Where("deleted_at IS NOT NULL AND deleted_at < ?", cutoff).
		Limit(100).Find(&assets).Error; err != nil {
		return err
	}
	if len(assets) == 0 {
		return nil
	}
	deleted := 0
	for _, asset := range assets {
		// 先删数据库记录，成功后再删存储文件，避免先删文件后 DB 删除失败导致
		// 回收站中显示已删除记录但图片 404（孤记录）。
		if err := w.db.WithContext(ctx).Unscoped().Delete(&asset).Error; err != nil {
			return err
		}
		if w.resolver != nil && !w.objectStillReferenced(ctx, asset) {
			engine, err := w.resolver.Engine(ctx, asset.StorageConfigID)
			if err == nil {
				_ = engine.Delete(ctx, asset.ObjectKey)
				for _, name := range DerivedObjects {
					_ = engine.Delete(ctx, asset.ObjectKey+".derived/"+name)
				}
			}
		}
		deleted++
	}
	log.Printf("trash cleanup: permanently deleted %d assets older than %s", deleted, cutoff.Format("2006-01-02"))
	return nil
}
