package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// MailConfig stores SMTP mail server configuration. Credentials are encrypted.
type MailConfig struct {
	ID          uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Provider    string         `gorm:"type:varchar(30);not null;uniqueIndex" json:"provider"`
	Host        string         `gorm:"type:varchar(255);not null" json:"host"`
	Port        int            `gorm:"not null;default:587" json:"port"`
	Username    string         `gorm:"type:text;not null;default:''" json:"username"`
	FromAddress string         `gorm:"type:varchar(320);not null" json:"from_address"`
	FromName    string         `gorm:"type:varchar(100);not null;default:''" json:"from_name"`
	UseTLS      bool           `gorm:"not null;default:true" json:"use_tls"`
	Credentials datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'" json:"-"`
	Enabled     bool           `gorm:"not null;default:true" json:"enabled"`
	IsDefault   bool           `gorm:"not null;default:false" json:"is_default"`
	CreatedAt   time.Time      `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"not null;default:now()" json:"updated_at"`
}

func (MailConfig) TableName() string { return "mail_configs" }
