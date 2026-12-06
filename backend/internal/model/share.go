package model

import (
	"time"

	"github.com/google/uuid"
)

// Share 公开分享链接：单资产（AssetID）或相册（AlbumID）二选一，可选密码与过期时间。
// Token 为分享标识（/s/:token）。
type Share struct {
	ID           uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	AssetID      *uuid.UUID `gorm:"type:uuid;index"                      json:"asset_id"` // 单资产模式；与 AlbumID 互斥
	AlbumID      *uuid.UUID `gorm:"type:uuid;index"                      json:"album_id"` // 相册模式
	Token        string     `gorm:"type:varchar(64);not null;uniqueIndex" json:"token"`
	PasswordHash string     `gorm:"type:varchar(255);not null;default:''" json:"-"`
	ExpiresAt    *time.Time `gorm:"index"                                 json:"expires_at"`
	CreatedBy    uuid.UUID  `gorm:"type:uuid;not null;index"              json:"created_by"`
	CreatedAt    time.Time  `gorm:"index"                                 json:"created_at"`
}

func (Share) TableName() string { return "shares" }

// ShareItem 分享快照：分享创建时相册内资产的副本（排序保留），相册后续增删不影响。
type ShareItem struct {
	ShareID   uuid.UUID `gorm:"type:uuid;primaryKey" json:"share_id"`
	AssetID   uuid.UUID `gorm:"type:uuid;primaryKey" json:"asset_id"`
	SortOrder int       `gorm:"not null;default:0"   json:"sort_order"`
}

func (ShareItem) TableName() string { return "share_items" }
