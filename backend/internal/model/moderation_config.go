package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ModerationConfig 内容审核配置（阿里云内容安全增强版 green-cip）。
type ModerationConfig struct {
	ID           uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Provider     string         `gorm:"type:varchar(30);not null;uniqueIndex" json:"provider"`             // 服务商标识，固定为 aliyun
	Region       string         `gorm:"type:varchar(50);not null;default:''" json:"region"`                // 地域，如 cn-shanghai
	EndpointType string         `gorm:"type:varchar(10);not null;default:'external'" json:"endpoint_type"` // 接入地址类型：external（外网）或 vpc（内网）
	Endpoint     string         `gorm:"type:text;not null;default:''" json:"endpoint"`                     // 自定义端点（留空则按 region+type 自动生成）
	Credentials  datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'" json:"-"`
	// 图片审核配置
	ImageService  string `gorm:"type:varchar(50);not null;default:'baselineCheck'" json:"image_service"` // 图片审核服务
	ReviewImage   bool   `gorm:"not null;default:true" json:"review_image"`
	MaxFrames     int    `gorm:"not null;default:10" json:"max_frames"`    // GIF/长图最大截帧数
	FrameInterval int    `gorm:"not null;default:1" json:"frame_interval"` // GIF/长图截帧间隔
	// 视频审核配置
	VideoService string `gorm:"type:varchar(50);not null;default:'videoDetection'" json:"video_service"` // 视频审核服务
	ReviewVideo  bool   `gorm:"not null;default:true" json:"review_video"`
	OfflineMode  bool   `gorm:"not null;default:false" json:"offline_mode"` // 视频近线检测模式
	// 异步审核轮询配置
	PollInterval int    `gorm:"not null;default:30" json:"poll_interval"`          // 轮询间隔（秒）
	PollTimeout  int    `gorm:"not null;default:600" json:"poll_timeout"`          // 轮询超时（秒），图片默认10分钟
	CallbackURL  string `gorm:"type:text;not null;default:''" json:"callback_url"` // 结果回调地址（为空时使用轮询）
	Seed         string `gorm:"type:varchar(64);not null;default:''" json:"-"`     // 回调签名随机字符串
	AliyunUID    string `gorm:"type:varchar(64);not null;default:''" json:"-"`     // 阿里云账号 UID（回调 checksum 验签用）
	// 通用
	Enabled   bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (ModerationConfig) TableName() string { return "moderation_configs" }
