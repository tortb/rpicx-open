package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// refresh_tokens.kind 的取值。管理员强制重置的随机令牌也落在同一张表里
// （admin/users.go ForcePasswordReset），但它不是会话令牌，刷新端点必须拒收，
// 否则「按链吊销」的逻辑会把它算进会话链。
const (
	RefreshKindSession   = "session"
	RefreshKindResetLink = "reset_link"
)

type RefreshToken struct {
	ID        uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID    uuid.UUID  `gorm:"type:uuid;not null;index"`
	SessionID *uuid.UUID `gorm:"type:uuid;index"`
	// FamilyID 是会话链 ID（Spec 12）：一次登录=一条链，轮换出的后继令牌共享同一链，
	// 复用检测判定盗用时按链整体吊销。值等于所属 sessions.id；无会话的历史行自成一条链。
	FamilyID  *uuid.UUID `gorm:"type:uuid;index"`
	TokenHash string     `gorm:"type:char(64);not null;uniqueIndex"`
	// Kind 区分令牌用途：session 是可刷新的会话令牌，reset_link 是管理员强制重置的随机令牌
	// （落在同一张表里，但绝不能被刷新端点接受）。
	Kind       string    `gorm:"type:varchar(20);not null;default:'session'"`
	ExpiresAt  time.Time `gorm:"not null;index"`
	RevokedAt  *time.Time
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
	// GraceUntil 是轮换后允许的并发容错窗口终点（Spec 12 §3.3）：窗口内的重复使用
	// 视为多标签页竞争而非盗用，超窗口的已作废令牌被再次使用才判定重放。
	GraceUntil *time.Time `gorm:"column:grace_until"`
	RotatedTo  string     `gorm:"type:char(64);column:rotated_to"`
	CreatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }

type Session struct {
	ID     uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID uuid.UUID `gorm:"type:uuid;not null;index" json:"user_id"`
	// RefreshToken 保留给回滚兼容（旧二进制只认这一列）：新代码与 CurrentTokenHash 同值写入。
	RefreshToken string `gorm:"type:char(64);not null;uniqueIndex" json:"-"`
	// CurrentTokenHash 是本条链当前的有效令牌哈希（Spec 12）：轮换改为原地更新这一列，
	// 不再每刷新一次插入一条会话行 —— 设备列表由此恢复成「一台设备一行」。
	CurrentTokenHash *string        `gorm:"type:char(64);column:current_token_hash;uniqueIndex" json:"-"`
	DeviceName       string         `gorm:"type:varchar(255);not null;default:''" json:"device_name"`
	UserAgent        string         `gorm:"type:text;not null;default:''" json:"user_agent"`
	IPAddress        string         `gorm:"type:inet;not null;default:'0.0.0.0'" json:"ip_address"`
	LastSeenAt       time.Time      `gorm:"not null;index" json:"last_seen_at"`
	ExpiresAt        time.Time      `gorm:"not null;index" json:"expires_at"`
	RevokedAt        *time.Time     `gorm:"index" json:"-"`
	CreatedAt        time.Time      `json:"created_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Session) TableName() string { return "sessions" }
