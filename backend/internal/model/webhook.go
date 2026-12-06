package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type WebhookConfig struct {
	ID        uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Name      string         `gorm:"type:varchar(100);not null"`
	URL       string         `gorm:"type:text;not null"`
	Secret    datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'" json:"-"`
	Events    datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'"`
	Enabled   bool           `gorm:"not null;default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (WebhookConfig) TableName() string { return "webhook_configs" }
