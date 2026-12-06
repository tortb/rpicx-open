package model

import (
	"time"

	"github.com/google/uuid"
)

// NotificationSent 记录已发送的通知，防重复发送。
type NotificationSent struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Type           string    `gorm:"type:varchar(50);not null;uniqueIndex:idx_notification_ref"`
	ReferenceID    string    `gorm:"type:varchar(100);not null;uniqueIndex:idx_notification_ref"`
	RecipientEmail string    `gorm:"type:varchar(320);not null"`
	CreatedAt      time.Time `gorm:"index"`
}

func (NotificationSent) TableName() string { return "notification_sent" }

const (
	NotifAssetBlocked       = "asset_blocked"
	NotifNodeHealth         = "node_health"
	// NotifLogExportDone 异步日志导出完成的通知（Spec 17-2）。
	// reference_id 用任务 ID：一个任务只会完成一次，重复投递（at-least-once）不该再发一封信。
	NotifLogExportDone = "log_export_done"
)
