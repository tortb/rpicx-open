package model

import (
	"time"

	"github.com/google/uuid"
)

// URL 封禁的三种粒度（Spec 02 一）。封禁的是「访问路径」而非单个资源：
//   - exact_path     精确访问路径（如某条分享链接 /s/xxx）
//   - object_key     单个对象 key（违规对象但原审核状态漏判，需紧急下架）
//   - project_prefix 整个项目前缀（如 "slug/"，批量处理某用户整个项目违规）
const (
	UrlBanExactPath     = "exact_path"
	UrlBanObjectKey     = "object_key"
	UrlBanProjectPrefix = "project_prefix"
)

// 封禁来源（Spec 17-1）：审核与手动封禁共用同一张表，用 source 区分事实来源。
//   - auto_moderation  审核判定违规后系统自动封禁，不等管理员动手
//   - manual_url       管理员按访问路径手动封禁（优先级最高，不被审核"通过"覆盖）
//   - manual_content   管理员按具体内容（资源）手动封禁
//   - user_report      用户举报成立后封禁
const (
	UrlBanSourceAutoModeration = "auto_moderation"
	UrlBanSourceManualURL      = "manual_url"
	UrlBanSourceManualContent  = "manual_content"
	UrlBanSourceUserReport     = "user_report"
)

// ValidUrlBanSource 校验封禁来源。
func ValidUrlBanSource(source string) bool {
	switch source {
	case UrlBanSourceAutoModeration, UrlBanSourceManualURL, UrlBanSourceManualContent, UrlBanSourceUserReport:
		return true
	}
	return false
}

// ValidUrlBanPatternType 校验封禁粒度是否为受支持的三种之一。
func ValidUrlBanPatternType(t string) bool {
	switch t {
	case UrlBanExactPath, UrlBanObjectKey, UrlBanProjectPrefix:
		return true
	}
	return false
}

// UrlBan 一条 URL 封禁记录。解封采用置 lifted_at（软解除）保留历史，不物理删除。
// 封禁/解封操作本身写统一审计日志（Spec 07/08），本表只承载「当前封禁事实」。
type UrlBan struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"    json:"id"`
	PatternType string    `gorm:"type:varchar(20);not null"                          json:"pattern_type"`
	// Source 封禁来源，空值按 manual_url 处理（历史行由迁移回填）。
	Source string `gorm:"type:varchar(32);not null;default:'manual_url';index" json:"source"`
	// AssetID 仅内容级封禁有值：关联 assets.id，用于「同一资源不重复封禁」的幂等判定。
	AssetID *uuid.UUID `gorm:"type:uuid" json:"asset_id,omitempty"`
	// ModerationInfo 审核服务商返回的类别与置信度摘要（JSON 文本，绝不含原图与下载地址）。
	ModerationInfo string     `gorm:"type:text;not null;default:''"                   json:"moderation_info"`
	Pattern        string     `gorm:"type:varchar(512);not null"                         json:"pattern"`
	Reason         string     `gorm:"type:varchar(255);not null;default:''"              json:"reason"`
	BannedBy       string     `gorm:"type:varchar(64);not null;default:''"               json:"banned_by"`
	BannedAt       time.Time  `gorm:"not null;default:now()"                             json:"banned_at"`
	ExpiresAt      *time.Time `json:"expires_at"`
	LiftedAt       *time.Time `json:"lifted_at"`
	LiftedBy       string     `gorm:"type:varchar(64);not null;default:''"               json:"lifted_by"`
}

func (UrlBan) TableName() string { return "url_bans" }
