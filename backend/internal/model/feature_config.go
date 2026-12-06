package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type FeatureConfig struct {
	ID               uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	FeatureKey       string         `gorm:"type:varchar(64);not null;uniqueIndex" json:"feature_key"`
	Enabled          bool           `gorm:"not null;default:false" json:"enabled"`
	Config           datatypes.JSON `gorm:"type:jsonb" json:"config"`
	EncryptedSecrets []byte         `gorm:"type:bytea" json:"-"`
	UpdatedBy        *uuid.UUID     `gorm:"type:uuid" json:"updated_by,omitempty"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

func (FeatureConfig) TableName() string { return "feature_configs" }
