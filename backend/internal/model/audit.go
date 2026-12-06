package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type AuditLog struct {
	ID         uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	ActorID    *uuid.UUID     `gorm:"type:uuid;index"`
	Action     string         `gorm:"type:varchar(100);not null;index"`
	Resource   string         `gorm:"type:varchar(100);not null;default:''"`
	ResourceID *uuid.UUID     `gorm:"type:uuid;index"`
	IPAddress  string         `gorm:"type:inet;not null;default:'0.0.0.0'"`
	UserAgent  string         `gorm:"type:text;not null;default:''"`
	Before     datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"`
	After      datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"`
	Metadata   datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"`
	// Spec 17-12：统一审计必填字段。角色与请求 ID 让「谁、在哪一次请求里做的」可关联，
	// 结果与状态码让「被拒绝的尝试」也能被检索到（旧数据这三列留空/0）。
	ActorRole  string    `gorm:"type:varchar(50);not null;default:''"`
	RequestID  string    `gorm:"type:varchar(64);not null;default:'';index"`
	Result     string    `gorm:"type:varchar(20);not null;default:''"`
	StatusCode int       `gorm:"not null;default:0"`
	CreatedAt  time.Time `gorm:"index"`
}

func (AuditLog) TableName() string { return "audit_logs" }
