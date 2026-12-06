package model

import (
	"time"

	"github.com/google/uuid"
)

type PhashBlacklist struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Hash      string    `gorm:"type:char(16);not null;uniqueIndex"`
	Distance  int       `gorm:"not null;default:8"`
	Reason    string    `gorm:"type:text;not null;default:''"`
	CreatedAt time.Time
}

func (PhashBlacklist) TableName() string { return "phash_blacklist" }
