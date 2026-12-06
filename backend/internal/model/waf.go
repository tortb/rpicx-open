package model

import (
	"time"

	"github.com/google/uuid"
)

// WAF 动作。log_only 用于新规则先观察误杀率再切 block。
const (
	WafActionBlock   = "block"
	WafActionLogOnly = "log_only"
)

// WafBlockLog 边缘 WAF 的拦截记录。它是统一日志体系里的第五类日志：
// 与 violation/api/admin 日志共用保留期配置、增量备份与归档清理，不另建一套存储。
type WafBlockLog struct {
	ID         uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	SourceIP   *string   `gorm:"type:inet"                                     json:"source_ip"`
	Method     string    `gorm:"type:varchar(10);not null;default:''"          json:"method"`
	Path       string    `gorm:"type:varchar(512);not null;default:''"         json:"path"`
	Query      string    `gorm:"type:varchar(1024);not null;default:''"        json:"query"`
	Host       string    `gorm:"type:varchar(255);not null;default:''"         json:"host"`
	RuleID     string    `gorm:"type:varchar(40);not null;default:''"          json:"rule_id"`
	RuleGroup  string    `gorm:"type:varchar(40);not null;default:''"          json:"rule_group"`
	Message    string    `gorm:"type:varchar(500);not null;default:''"         json:"message"`
	MatchedArg string    `gorm:"type:varchar(500);not null;default:''"         json:"matched_arg"`
	Action     string    `gorm:"type:varchar(20);not null;default:'block'"     json:"action"`
	StatusCode int       `gorm:"not null;default:403"                          json:"status_code"`
	UserAgent  string    `gorm:"type:varchar(255);not null;default:''"         json:"user_agent"`
	NodeName   string    `gorm:"type:varchar(64);not null;default:''"          json:"node_name"`
	CreatedAt  time.Time `json:"created_at"`
}

func (WafBlockLog) TableName() string { return "waf_block_logs" }

// WafAllowlist 管理员手动加白的来源，用于误杀止血。
type WafAllowlist struct {
	ID        uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	IPCidr    string     `gorm:"type:varchar(64);not null;uniqueIndex"          json:"ip_cidr"`
	RuleID    string     `gorm:"type:varchar(40);not null;default:''"           json:"rule_id"`
	Reason    string     `gorm:"type:varchar(255);not null;default:''"          json:"reason"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy string     `gorm:"type:varchar(64);not null;default:''"           json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (WafAllowlist) TableName() string { return "waf_allowlist" }
