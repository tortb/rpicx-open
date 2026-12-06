package model

import (
	"time"

	"github.com/google/uuid"
)

type ModerationAudit struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	AssetID    uuid.UUID `gorm:"type:uuid;not null;index"`
	FromStatus string    `gorm:"type:varchar(20);not null"`
	ToStatus   string    `gorm:"type:varchar(20);not null"`
	Provider   string    `gorm:"type:varchar(50);not null;default:''"`
	Reason     string    `gorm:"type:text;not null;default:''"`
	CreatedAt  time.Time
}

func (ModerationAudit) TableName() string { return "moderation_audits" }
