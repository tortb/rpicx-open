package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ExternalIdentity struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID     uuid.UUID `gorm:"type:uuid;not null;index"`
	Provider   string    `gorm:"type:varchar(30);not null"`
	ProviderID string    `gorm:"type:varchar(255);not null"`
	Email      string    `gorm:"type:varchar(320);not null;default:''"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

func (ExternalIdentity) TableName() string { return "external_identities" }
