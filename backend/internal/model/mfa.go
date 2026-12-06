package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MFAFactor struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID         uuid.UUID `gorm:"type:uuid;not null;uniqueIndex"`
	TOTPSecret     string    `gorm:"type:text;not null" json:"-"`
	RecoveryHashes []byte    `gorm:"type:jsonb;not null;default:'[]'" json:"-"`
	Enabled        bool      `gorm:"not null;default:false"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      gorm.DeletedAt `gorm:"index"`
}

func (MFAFactor) TableName() string { return "mfa_factors" }
