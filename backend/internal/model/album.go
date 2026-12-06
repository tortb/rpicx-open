package model

import (
	"time"

	"github.com/google/uuid"
)

// Album represents a user-created collection of assets.
type Album struct {
	ID          uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	Name        string     `gorm:"type:varchar(200);not null" json:"name"`
	Description string     `gorm:"type:text;not null;default:''" json:"description"`
	CoverAsset  *uuid.UUID `json:"cover_asset,omitempty"`
	IsPublic    bool       `gorm:"not null;default:false" json:"is_public"`
	CreatedAt   time.Time  `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"not null;default:now()" json:"updated_at"`
	DeletedAt   *time.Time `gorm:"index" json:"-"`
}

func (Album) TableName() string { return "albums" }

// AlbumAsset links assets to albums (many-to-many).
type AlbumAsset struct {
	AlbumID   uuid.UUID `gorm:"type:uuid;primaryKey;uniqueIndex:uq_album_asset" json:"album_id"`
	AssetID   uuid.UUID `gorm:"type:uuid;primaryKey;uniqueIndex:uq_album_asset" json:"asset_id"`
	SortOrder int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt time.Time `gorm:"not null;default:now()" json:"created_at"`
}

func (AlbumAsset) TableName() string { return "album_assets" }

// AlbumCollaborator grants access to another user for a shared album.
type AlbumCollaborator struct {
	AlbumID   uuid.UUID `gorm:"type:uuid;primaryKey;uniqueIndex:uq_album_collab" json:"album_id"`
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey;uniqueIndex:uq_album_collab" json:"user_id"`
	Role      string    `gorm:"type:varchar(20);not null;default:'viewer';check:role IN ('viewer','editor')" json:"role"`
	CreatedAt time.Time `gorm:"not null;default:now()" json:"created_at"`
}

func (AlbumCollaborator) TableName() string { return "album_collaborators" }
