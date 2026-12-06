package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ViolationLog 文件违规日志：审核驳回、URL 封禁、举报成立、下架。
type ViolationLog struct {
	ID            uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	AssetID       *uuid.UUID     `gorm:"type:uuid"                                      json:"asset_id"`
	UserID        *uuid.UUID     `gorm:"type:uuid"                                      json:"user_id"`
	ViolationType string         `gorm:"type:varchar(50);not null"                      json:"violation_type"`
	Detail        datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"               json:"detail"`
	CreatedAt     time.Time      `gorm:"index"                                          json:"created_at"`
}

func (ViolationLog) TableName() string { return "violation_logs" }

// UserActionLog 用户操作日志：用户本人可见（账号安全记录），管理员亦可查询。
type UserActionLog struct {
	ID        uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID    uuid.UUID      `gorm:"type:uuid;not null"                             json:"user_id"`
	Action    string         `gorm:"type:varchar(50);not null"                      json:"action"`
	IPAddress *string        `gorm:"type:inet"                                      json:"ip_address"`
	UserAgent string         `gorm:"type:varchar(255);not null;default:''"          json:"user_agent"`
	Detail    datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"               json:"detail"`
	CreatedAt time.Time      `gorm:"index"                                          json:"created_at"`
}

func (UserActionLog) TableName() string { return "user_action_logs" }

// ApiAccessLog 用户 API 调用日志：仅记录以 API Key 鉴权的数据面调用。
// user_agent / referer / query_string 是定位恶意调用与盗链的必要上下文：出口 IP 可能对应大量
// 不同客户端，只有路径 + IP 无法区分是谁在刷。
type ApiAccessLog struct {
	ID          uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	APIKeyID    *uuid.UUID `gorm:"type:uuid"                                      json:"api_key_id"`
	ProjectID   *uuid.UUID `gorm:"type:uuid"                                      json:"project_id"`
	UserID      *uuid.UUID `gorm:"type:uuid"                                      json:"user_id"`
	Endpoint    string     `gorm:"type:varchar(255);not null;default:''"          json:"endpoint"`
	Method      string     `gorm:"type:varchar(10);not null;default:''"           json:"method"`
	StatusCode  int        `json:"status_code"`
	LatencyMs   int        `json:"latency_ms"`
	IPAddress   *string    `gorm:"type:inet"                                      json:"ip_address"`
	UserAgent   string     `gorm:"type:varchar(512);not null;default:''"          json:"user_agent"`
	Referer     string     `gorm:"type:varchar(1024);not null;default:''"         json:"referer"`
	QueryString string     `gorm:"type:text;not null;default:''"                  json:"query_string"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (ApiAccessLog) TableName() string { return "api_access_logs" }

// AdminAccessLog 系统远程访问日志：管理员/运维的后台操作，仅管理员可见。
type AdminAccessLog struct {
	ID         uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	AdminID    uuid.UUID      `gorm:"type:uuid;not null"                             json:"admin_id"`
	Action     string         `gorm:"type:varchar(100);not null"                     json:"action"`
	TargetType string         `gorm:"type:varchar(50);not null;default:''"           json:"target_type"`
	TargetID   *uuid.UUID     `gorm:"type:uuid"                                      json:"target_id"`
	IPAddress  *string        `gorm:"type:inet"                                      json:"ip_address"`
	Detail     datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"               json:"detail"`
	CreatedAt  time.Time      `gorm:"index"                                          json:"created_at"`
}

func (AdminAccessLog) TableName() string { return "admin_access_logs" }

// LogRetentionPolicy 各类日志的在线保留期与对象存储备份保留期。
// 天数下限 180 天对应网安法第 21 条「日志留存不少于六个月」，最终取值仍需合规确认。
type LogRetentionPolicy struct {
	LogTable       string    `gorm:"type:varchar(50);primaryKey" json:"log_table"`
	OnlineDays     int       `gorm:"not null"                    json:"online_days"`
	BackupDays     int       `gorm:"not null"                    json:"backup_days"`
	ArchiveEnabled bool      `gorm:"not null;default:true"       json:"archive_enabled"`
	Note           string    `gorm:"type:varchar(255);not null;default:''" json:"note"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (LogRetentionPolicy) TableName() string { return "log_retention_policies" }

// LogArchiveJob 增量备份作业台账：清理在线数据以「已备份且校验通过」为前置条件。
type LogArchiveJob struct {
	ID              uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	LogTable        string     `gorm:"type:varchar(50);not null"                      json:"log_table"`
	PeriodStart     time.Time  `json:"period_start"`
	PeriodEnd       time.Time  `json:"period_end"`
	RowCount        int64      `json:"row_count"`
	ObjectKey       string     `gorm:"type:varchar(512);not null;default:''"          json:"object_key"`
	StorageConfigID *uuid.UUID `gorm:"type:uuid"                                      json:"storage_config_id"`
	SizeBytes       int64      `json:"size_bytes"`
	SHA256          string     `gorm:"type:char(64);not null;default:''"              json:"sha256"`
	Status          string     `gorm:"type:varchar(20);not null;default:'pending'"    json:"status"`
	Error           string     `gorm:"type:text;not null;default:''"                  json:"error"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (LogArchiveJob) TableName() string { return "log_archive_jobs" }
