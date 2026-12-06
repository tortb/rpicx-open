package model

import "github.com/google/uuid"

type LivePhotoPart struct {
	LiveAssetID uuid.UUID `gorm:"type:uuid;primaryKey"`
	AssetID     uuid.UUID `gorm:"type:uuid;primaryKey"`
	Role        string    `gorm:"type:varchar(10);not null"`
}

func (LivePhotoPart) TableName() string { return "live_photo_parts" }
