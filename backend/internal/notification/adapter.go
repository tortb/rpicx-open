package notification

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// Adapter 通知适配器，实现各模块需要的通知接口。
type Adapter struct {
	svc *Service
	db  *gorm.DB
}

func NewAdapter(svc *Service, db *gorm.DB) *Adapter {
	return &Adapter{svc: svc, db: db}
}

// OnAssetBlocked 资产被审核封禁后发送邮件通知。
func (a *Adapter) OnAssetBlocked(ctx context.Context, assetID, fileName, reason string) error {
	uid, err := uuid.Parse(assetID)
	if err != nil {
		return err
	}
	var asset model.Asset
	if err := a.db.WithContext(ctx).Select("user_id, original_name").First(&asset, "id = ?", uid).Error; err != nil {
		return err
	}
	email, err := GetUserEmail(ctx, a.db, asset.UserID)
	if err != nil {
		return err
	}
	name := fileName
	if name == "" {
		name = asset.OriginalName
	}
	return a.svc.SendAssetBlocked(ctx, email, name, assetID, reason)
}