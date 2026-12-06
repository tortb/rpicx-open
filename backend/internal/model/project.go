package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Project 项目：对象存储 + 自定义域名接入的隔离单元（多租户）。
type Project struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(100);not null"                     json:"name"`
	Slug        string    `gorm:"type:varchar(100);not null;uniqueIndex"         json:"slug"`
	Description string    `gorm:"type:text;not null;default:''"                  json:"description"`
	CreatedBy   uuid.UUID `gorm:"type:uuid;not null;index"                       json:"created_by"`
	Status      string    `gorm:"type:varchar(20);not null;default:'active'"     json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Project) TableName() string { return "projects" }

// ProjectRole 项目成员角色（权限等级从高到低）。
const (
	ProjectRoleOwner     = "owner"
	ProjectRoleAdmin     = "admin"
	ProjectRoleDeveloper = "developer"
	ProjectRoleViewer    = "viewer"
)

// ProjectMember 项目成员。
type ProjectMember struct {
	ProjectID uuid.UUID `gorm:"type:uuid;primaryKey" json:"project_id"`
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey;index" json:"user_id"`
	Role      string    `gorm:"type:varchar(20);not null;default:'viewer'" json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func (ProjectMember) TableName() string { return "project_members" }

// ProjectAPIKey 项目级 API Key：数据库仅保存 KeyHash（sha256）与 KeyPrefix（展示用前缀）。
type ProjectAPIKey struct {
	ID         uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ProjectID  uuid.UUID      `gorm:"type:uuid;not null;index"                       json:"project_id"`
	UserID     uuid.UUID      `gorm:"type:uuid;not null"                             json:"user_id"`
	Name       string         `gorm:"type:varchar(100);not null"                     json:"name"`
	KeyHash    string         `gorm:"type:char(64);not null;uniqueIndex"             json:"-"`
	KeyPrefix  string         `gorm:"type:varchar(16);not null"                      json:"key_prefix"`
	Scopes     datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'"               json:"scopes"`
	LastUsedAt *time.Time     `json:"last_used_at"`
	RevokedAt  *time.Time     `json:"revoked_at"`
	// ExpiresAt 为空表示永不过期（既有 Key 与长期集成凭据的兼容语义）。
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (ProjectAPIKey) TableName() string { return "project_api_keys" }

// UploadSessionStatus 上传会话状态。
const (
	UploadStatusPending  = "pending"
	UploadStatusUploaded = "uploaded"
	UploadStatusFailed   = "failed"
)

// UploadSession 上传会话：浏览器通过 Presigned URL 直传对象存储，服务器只做控制面。
// ModerationStatus 为审核状态（Spec 5.1）：所有项目上传文件必须经过内容审核，访问必须过 gatekeeper。
type UploadSession struct {
	ID               uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ProjectID        uuid.UUID  `gorm:"type:uuid;not null;index"                       json:"project_id"`
	StorageConfigID  uuid.UUID  `gorm:"type:uuid;not null;index"                       json:"storage_config_id"`
	UserID           uuid.UUID  `gorm:"type:uuid;not null;index"                       json:"user_id"`
	ObjectKey        string     `gorm:"type:text;not null"                             json:"object_key"`
	Filename         string     `gorm:"type:text;not null;default:''"                  json:"filename"`
	ContentType      string     `gorm:"type:varchar(255);not null;default:''"          json:"content_type"`
	SizeBytes        int64      `gorm:"not null;default:0"                             json:"size_bytes"`
	Status           string     `gorm:"type:varchar(20);not null;default:'pending'"    json:"status"`
	ModerationStatus string     `gorm:"type:varchar(20);not null;default:'pending-review'" json:"moderation_status"`
	ModerationReason string     `gorm:"type:text;not null;default:''"                  json:"moderation_reason,omitempty"`
	UploadedAt       *time.Time `json:"uploaded_at"`
	ExpiresAt        time.Time  `json:"expires_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (UploadSession) TableName() string { return "upload_sessions" }

// ProjectLog 项目操作日志：SecretKey 等敏感信息禁止写入 Error 字段。
type ProjectLog struct {
	ID         uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	ProjectID  uuid.UUID  `gorm:"type:uuid;not null;index"                       json:"project_id"`
	UserID     *uuid.UUID `gorm:"type:uuid;index"                                json:"user_id"`
	Action     string     `gorm:"type:varchar(100);not null;index"               json:"action"`
	Resource   string     `gorm:"type:varchar(100);not null;default:''"          json:"resource"`
	ResourceID *uuid.UUID `gorm:"type:uuid"                                      json:"resource_id"`
	IPAddress  string     `gorm:"type:inet;not null;default:'0.0.0.0'"           json:"ip_address"`
	UserAgent  string     `gorm:"type:text;not null;default:''"                  json:"user_agent"`
	Result     string     `gorm:"type:varchar(20);not null;default:'success'"    json:"result"`
	Error      string     `gorm:"type:text;not null;default:''"                  json:"error"`
	CreatedAt  time.Time  `gorm:"index"                                          json:"created_at"`
}

func (ProjectLog) TableName() string { return "project_logs" }
