package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type OAuthConfig struct {
	ID          uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Provider    string         `gorm:"type:varchar(30);not null;uniqueIndex"         json:"provider"`
	ClientID    string         `gorm:"type:text;not null"                            json:"client_id"`
	RedirectURL string         `gorm:"type:text;not null"                            json:"redirect_url"`
	Credentials datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"              json:"-"`
	Enabled     bool           `gorm:"not null;default:false"                        json:"enabled"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (OAuthConfig) TableName() string { return "oauth_configs" }
