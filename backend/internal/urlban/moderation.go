package urlban

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// ModerationBlockSink 把「审核判定违规」接进同一套封禁事实（Spec 17-1）：
// service.ModerationFSM 在 pending/approved → blocked 的真实转移后调用它。
//
// 三条口径：
//   - 幂等：该资产已有生效封禁（含此前手动封的）就直接返回，重复回调不叠加记录；
//   - 手动优先：已存在覆盖该路径的封禁（manual_url / project_prefix 等）时不改写它，
//     审核结果不能把管理员的手动封禁「通过」掉；
//   - 不吞掉封禁失败：返回错误让调用方（审核回调/worker）知道内容未被拦住。
func (s *Service) ModerationBlockSink(assetLookup AssetLookup) func(ctx context.Context, assetID uuid.UUID, provider, reason string) error {
	return func(ctx context.Context, assetID uuid.UUID, provider, reason string) error {
		if assetID == uuid.Nil {
			return errors.New("审核封禁缺少资源 ID")
		}
		objectKey, err := assetLookup.ObjectKey(ctx, assetID)
		if err != nil {
			return err
		}
		if objectKey == "" {
			return errors.New("审核封禁缺少对象路径")
		}
		// 生效中的封禁（不论来源）已覆盖该路径：不再重复写入。
		matched, checkErr := s.Check(ctx, objectKey)
		if checkErr != nil {
			return checkErr
		}
		if matched != nil {
			return nil
		}
		info := ""
		if payload, marshalErr := json.Marshal(map[string]string{"provider": provider, "reason": reason}); marshalErr == nil {
			info = string(payload)
		}
		if _, createErr := s.Create(ctx, CreateInput{
			PatternType:    model.UrlBanObjectKey,
			Pattern:        objectKey,
			Reason:         "内容审核判定违规，系统自动封禁",
			Source:         model.UrlBanSourceAutoModeration,
			AssetID:        &assetID,
			ModerationInfo: info,
		}, "moderation:"+provider); createErr != nil {
			return createErr
		}
		log.Printf("moderation auto-ban: asset=%s object_key banned (provider=%s)", assetID, provider)
		return nil
	}
}

// AssetLookup 取资源的对象路径（拆出来避免 urlban 直接依赖 assets 表的访问代码）。
type AssetLookup interface {
	ObjectKey(ctx context.Context, assetID uuid.UUID) (string, error)
}

// GORMAssetLookup 是 AssetLookup 的默认实现。
type GORMAssetLookup struct{ db *gorm.DB }

func NewGORMAssetLookup(db *gorm.DB) *GORMAssetLookup { return &GORMAssetLookup{db: db} }

func (l *GORMAssetLookup) ObjectKey(ctx context.Context, assetID uuid.UUID) (string, error) {
	var asset model.Asset
	if err := l.db.WithContext(ctx).Select("object_key").First(&asset, "id = ?", assetID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return asset.ObjectKey, nil
}
