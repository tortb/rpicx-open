package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type APIToken struct {
	ID     uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID uuid.UUID `gorm:"type:uuid;not null;index"`
	Name   string    `gorm:"type:varchar(100);not null"`
	// TokenHash 为令牌哈希，仅供服务端校验使用，禁止序列化后返回给客户端。
	TokenHash  string         `gorm:"type:char(64);not null;uniqueIndex" json:"-"`
	Scopes     datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'"`
	ExpiresAt  *time.Time     `gorm:"index"`
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

func (APIToken) TableName() string { return "api_tokens" }
