package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type User struct {
	ID            uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Email         string     `gorm:"type:varchar(320);uniqueIndex"        json:"email"`
	Phone         *string    `gorm:"type:varchar(32);uniqueIndex" json:"phone,omitempty"`
	PhoneVerified bool       `gorm:"not null;default:false" json:"phone_verified"`
	PasswordHash  string     `gorm:"type:varchar(255);not null"                    json:"-"`
	Nickname      string     `gorm:"type:varchar(100);not null;default:''"         json:"nickname"`
	AvatarURL     string     `gorm:"type:text;not null;default:''"                 json:"avatar_url"`
	Role          string     `gorm:"type:varchar(20);not null;default:'user'"      json:"role"`
	BannedAt      *time.Time `gorm:"index"                                         json:"banned_at"`
	BanReason     string     `gorm:"type:text;not null;default:''"                 json:"ban_reason"`
	// TokenVersion 在「改密 / 全设备登出 / 刷新令牌重放」时递增，用于立即吊销已签发的
	// Access Token（JWT 无状态，无法逐条撤销）。中间件比对 JWT 中的 ver 与库中该值。
	TokenVersion        int   `gorm:"not null;default:0"                            json:"-"`
	// StorageQuotaBytes 是用户当前生效的配额（注册时取系统默认值，管理员可单独调整）。
	StorageQuotaBytes   int64 `gorm:"not null;default:0"                            json:"storage_quota_bytes"`
	StorageUsedBytes    int64 `gorm:"not null;default:0"                            json:"storage_used_bytes"`
	DailyUploadCount    int64 `gorm:"not null;default:0"                            json:"daily_upload_count"`
	MonthlyTrafficBytes int64 `gorm:"not null;default:0"                            json:"monthly_traffic_bytes"`
	RegisterIP            string     `gorm:"type:inet" json:"register_ip"`
	LastLoginIP           string     `gorm:"type:inet" json:"last_login_ip"`
	DeactivateStatus      string     `gorm:"type:varchar(20);not null;default:'none'" json:"deactivate_status"`
	DeactivateRequestedAt *time.Time `json:"deactivate_requested_at"`
	// PreferredLanguage 账号语言偏好（Spec 09）：空串表示未设置，按 cookie/浏览器判定。
	PreferredLanguage string         `gorm:"type:varchar(16);not null;default:''" json:"preferred_language"`
	RefererPolicy     datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"              json:"referer_policy"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index"                                         json:"-"`
}

func (User) TableName() string { return "users" }

// StorageSource 文件实际所在的存储标识：列表/详情按此呈现「这个文件存在哪」。
// 仅暴露展示需要的名称、驱动、桶名与是否默认，Endpoint 与凭证一律不下发。
type StorageSource struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Driver    string    `json:"driver"`
	Bucket    string    `json:"bucket"`
	IsDefault bool      `json:"is_default"`
}

type Asset struct {
	ID              uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID          uuid.UUID `gorm:"type:uuid;not null;index"              json:"user_id"`
	User            *User     `gorm:"foreignKey:UserID"                     json:"user,omitempty"`
	StorageConfigID uuid.UUID `gorm:"type:uuid;not null;index"              json:"storage_config_id"`
	// Storage 为查询时附带（非数据库列）的存储来源标识，供文件列表展示与筛选。
	Storage           *StorageSource `gorm:"-" json:"storage,omitempty"`
	ObjectKey         string         `gorm:"type:text;not null"                    json:"object_key"`
	OriginalName      string         `gorm:"type:text;not null"                    json:"original_name"`
	MediaType         string         `gorm:"type:varchar(20);not null"             json:"media_type"`
	MIMEType          string         `gorm:"type:varchar(255);not null"            json:"mime_type"`
	SizeBytes         int64          `gorm:"not null"                              json:"size_bytes"`
	MD5               string         `gorm:"type:char(32);not null"                json:"md5"`
	SHA256            string         `gorm:"type:char(64);not null"                json:"sha256"`
	Status            string         `gorm:"type:varchar(20);not null;default:'pending';index"        json:"status"`
	ModerationStatus  string         `gorm:"type:varchar(20);not null;default:'pending-review';index" json:"moderation_status"`
	ClientBatchID     string         `gorm:"type:varchar(100);index"               json:"client_batch_id"`
	ContentIdentifier string         `gorm:"type:varchar(255);index"               json:"content_identifier"`
	ShotAt            *time.Time     `gorm:"index"                                 json:"shot_at"`
	CreatedAt         time.Time      `gorm:"index"                                 json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index"                             json:"deleted_at"`
}

func (Asset) TableName() string { return "assets" }

type MediaMetadata struct {
	AssetID      uuid.UUID      `gorm:"type:uuid;primaryKey"`
	EXIF         datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"`
	Width        int
	Height       int
	DurationMS   int64
	FrameRate    string `gorm:"type:varchar(32)"`
	Codec        string `gorm:"type:varchar(100)"`
	Latitude     *float64
	Longitude    *float64
	CameraMake   string `gorm:"type:varchar(100)"`
	CameraModel  string `gorm:"type:varchar(100)"`
	ISO          int
	FocalLength  string `gorm:"type:varchar(32)"`
	ShutterSpeed string `gorm:"type:varchar(32)"`
	Blurhash     string `gorm:"type:varchar(255)"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (MediaMetadata) TableName() string { return "media_metadata" }

type StorageConfig struct {
	ID          uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Name        string         `gorm:"type:varchar(100);not null"                    json:"name"`
	Driver      string         `gorm:"type:varchar(20);not null"                     json:"driver"`
	Endpoint    string         `gorm:"type:text;not null"                            json:"endpoint"`
	Bucket      string         `gorm:"type:varchar(255);not null"                    json:"bucket"`
	Region      string         `gorm:"type:varchar(100);not null;default:''"         json:"region"`
	BasePath    string         `gorm:"type:text;not null;default:''"                 json:"base_path"`
	CDNDomain   string         `gorm:"type:text;not null;default:''"                 json:"cdn_domain"`
	Credentials datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"              json:"-"`
	IsDefault   bool           `gorm:"not null;default:false"                        json:"is_default"`
	Enabled     bool           `gorm:"not null;default:true"                         json:"enabled"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

func (StorageConfig) TableName() string { return "storage_configs" }
