package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Spec 13：站点公示信息。JSONB 字段约定（i18n / 列表）：
//   - *_i18n：{"zh-CN": "...", "zh-TW": "...", "en": "...", "fr": "..."}，缺失回落到平台预设；
//   - hosts / show_on / locales：字符串数组，空数组语义见各字段注释。
//
// 注意：形如 XxxI18N 的字段必须显式写 column:*_i18n——gorm 的默认命名会把结尾的 "I18N"
// 拆成 "i18_n"，与 0074_site_info.sql 里的 *_i18n 列名不一致（读写都会报列不存在）。

const (
	SiteFileKindQR = "qr"

	SiteFileStatusReady   = "ready"
	SiteFileStatusPending = "pending"
)

// SiteProfile 是站点级公示配置（单例行，id 恒为 1）。
type SiteProfile struct {
	ID                 int            `gorm:"primaryKey"                                       json:"id"`
	ICPEnabled         bool           `json:"icp_enabled"`
	ICPNumber          string         `gorm:"type:text;not null;default:''"                    json:"icp_number"`
	PoliceEnabled      bool           `json:"police_enabled"`
	PoliceNumber       string         `gorm:"type:text;not null;default:''"                    json:"police_number"`
	PoliceCode         string         `gorm:"type:text;not null;default:''"                    json:"police_code"`
	PoliceLinkTemplate string         `gorm:"type:text;not null;default:''"                    json:"police_link_template"`
	Hosts              datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'"                 json:"hosts"`
	CompanyName        string         `gorm:"type:text;not null;default:''"                    json:"company_name"`
	StartYear          *int           `json:"start_year"`
	CopyrightI18N      datatypes.JSON `gorm:"column:copyright_i18n;type:jsonb;not null;default:'{}'" json:"copyright_i18n"`
	UpdatedBy          *uuid.UUID     `gorm:"type:uuid"                                        json:"updated_by"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func (SiteProfile) TableName() string { return "site_profile" }

// SiteFile 是公示功能产生的图片（二维码 / 已加水印的资质图）。原始上传的资质图不落盘，
// 只保存服务端加水印并重编码后的版本。
type SiteFile struct {
	ID          uuid.UUID  `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Kind        string     `gorm:"type:varchar(24);not null"                      json:"kind"`
	Status      string     `gorm:"type:varchar(16);not null;default:'ready'"      json:"status"`
	ObjectKey   string     `gorm:"type:text;not null;default:''"                  json:"-"`
	ContentType string     `gorm:"type:varchar(64);not null;default:''"           json:"content_type"`
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	SizeBytes   int64      `json:"size_bytes"`
	Source      string     `gorm:"type:varchar(16);not null;default:'upload'"     json:"source"`
	CreatedBy   *uuid.UUID `gorm:"type:uuid"                                      json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (SiteFile) TableName() string { return "site_files" }

// ContactChannel 是联系我们页/页脚/错误页展示的一个联系渠道。
type ContactChannel struct {
	ID              uuid.UUID      `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Platform        string         `gorm:"type:varchar(32);not null"                      json:"platform"`
	Value           string         `gorm:"type:varchar(512);not null;default:''"          json:"value"`
	CanonicalURL    string         `gorm:"type:text;not null;default:''"                  json:"canonical_url"`
	QRFileID        *uuid.UUID     `gorm:"type:uuid"                                      json:"qr_file_id"`
	Enabled         bool           `json:"enabled"`
	SortOrder       int            `json:"sort_order"`
	ShowOn          datatypes.JSON `gorm:"type:jsonb;not null"                            json:"show_on"`
	Locales         datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'"               json:"locales"`
	TitleI18N       datatypes.JSON `gorm:"column:title_i18n;type:jsonb;not null;default:'{}'"    json:"title_i18n"`
	DescriptionI18N datatypes.JSON `gorm:"column:description_i18n;type:jsonb;not null;default:'{}'" json:"description_i18n"`
	CreatedBy       *uuid.UUID     `gorm:"type:uuid"                                      json:"created_by"`
	UpdatedBy       *uuid.UUID     `gorm:"type:uuid"                                      json:"updated_by"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func (ContactChannel) TableName() string { return "contact_channels" }
