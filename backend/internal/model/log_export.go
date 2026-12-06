package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// 异步日志导出任务状态（Spec 17-2）。
// 状态流转：pending -> running -> done | failed；done 且过了 expires_at 由清理作业置 expired。
const (
	LogExportStatusPending = "pending"
	LogExportStatusRunning = "running"
	LogExportStatusDone    = "done"
	LogExportStatusFailed  = "failed"
	// LogExportStatusExpired 产物文件已被清理，任务记录仍保留以供审计追溯。
	LogExportStatusExpired = "expired"
)

// LogExportTask 一次异步日志导出：数据量超过同步上限时由它承接。
//
// 只存「怎么导」和「导到哪」，不存数据本身：filters 原样保存发起人提交的条件，
// 执行时按发起人的权限重新查询（因此任务永远不会导出比发起人当时可见范围更多的内容）。
// file_path 是私有目录内的相对文件名，下载必须走鉴权接口，不对外静态暴露。
type LogExportTask struct {
	ID       uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ActorID  uuid.UUID      `gorm:"type:uuid;not null"                             json:"actor_id"`
	LogTable string         `gorm:"type:varchar(50);not null"                      json:"log_table"`
	Filters  datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"               json:"filters"`
	Format   string         `gorm:"type:varchar(10);not null;default:'txt'"        json:"format"`
	Status   string         `gorm:"type:varchar(20);not null;default:'pending'"    json:"status"`
	// Plain 表示本次导出是否包含未脱敏的邮箱/手机号（仅超级管理员可为 true）。
	Plain      bool       `gorm:"not null;default:false"                        json:"plain"`
	RowCount   int64      `                                                    json:"row_count"`
	FilePath   string     `gorm:"type:varchar(512);not null;default:''"         json:"file_path"`
	FileName   string     `gorm:"type:varchar(255);not null;default:''"         json:"file_name"`
	Error      string     `gorm:"type:text;not null;default:''"                 json:"error"`
	CreatedAt  time.Time  `gorm:"index"                                         json:"created_at"`
	UpdatedAt  time.Time  `                                                    json:"updated_at"`
	ExpiresAt  time.Time  `gorm:"not null"                                      json:"expires_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func (LogExportTask) TableName() string { return "log_export_tasks" }
