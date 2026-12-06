package admin

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/security"
)

// ModerationConfigService 内容审核配置管理。
type ModerationConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewModerationConfigService(db *gorm.DB, encrypter *security.Encrypter) (*ModerationConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("db and encrypter are required")
	}
	return &ModerationConfigService{db: db, encrypter: encrypter}, nil
}

func (s *ModerationConfigService) List(ctx context.Context) ([]model.ModerationConfig, error) {
	var configs []model.ModerationConfig
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

func (s *ModerationConfigService) Save(ctx context.Context, cfg *model.ModerationConfig, credentials map[string]string) error {
	if cfg.Provider == "" {
		return errors.New("provider is required")
	}
	if cfg.ID == uuid.Nil {
		cfg.ID = uuid.New()
	}
	if len(credentials) > 0 {
		enc, err := security.EncryptCredentials(s.encrypter, "moderation-config:"+cfg.ID.String(), credentials)
		if err != nil {
			return fmt.Errorf("encrypt moderation credentials: %w", err)
		}
		cfg.Credentials = enc
	} else if cfg.ID != uuid.Nil {
		// 编辑时未提供新凭证，保留已有凭证；
		// seed / aliyun_uid 不参与回显，留空表示保持不变
		var existing model.ModerationConfig
		if err := s.db.WithContext(ctx).First(&existing, "id = ?", cfg.ID).Error; err == nil {
			cfg.Credentials = existing.Credentials
			if cfg.Seed == "" {
				cfg.Seed = existing.Seed
			}
			if cfg.AliyunUID == "" {
				cfg.AliyunUID = existing.AliyunUID
			}
		}
	}
	return s.db.WithContext(ctx).Save(cfg).Error
}

func (s *ModerationConfigService) Delete(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Delete(&model.ModerationConfig{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("moderation config not found")
	}
	return nil
}

func (s *ModerationConfigService) Credentials(ctx context.Context, id uuid.UUID) (map[string]string, error) {
	var cfg model.ModerationConfig
	if err := s.db.WithContext(ctx).First(&cfg, "id = ?", id).Error; err != nil {
		return nil, err
	}
	if len(cfg.Credentials) == 0 {
		return map[string]string{}, nil
	}
	return security.DecryptCredentials(s.encrypter, "moderation-config:"+id.String(), cfg.Credentials)
}

// ModerationRuntime 运行时审核配置，用于初始化审核 Provider。
type ModerationRuntime struct {
	Region          string
	EndpointType    string
	Endpoint        string
	AccessKeyID     string
	AccessKeySecret string
	ImageService    string
	VideoService    string
	ReviewImage     bool
	ReviewVideo     bool
	MaxFrames       int
	FrameInterval   int
	OfflineMode     bool
	PollInterval    int
	PollTimeout     int
	CallbackURL     string
	Seed            string
	AliyunUID       string
}

// Runtime 返回第一个启用的审核配置的完整运行时参数。
func (s *ModerationConfigService) Runtime(ctx context.Context) (*ModerationRuntime, error) {
	var cfgs []model.ModerationConfig
	if err := s.db.WithContext(ctx).Where("enabled = true").Limit(1).Find(&cfgs).Error; err != nil {
		return nil, err
	}
	if len(cfgs) == 0 {
		return nil, errors.New("no enabled moderation config")
	}
	cfg := cfgs[0]
	creds, err := s.Credentials(ctx, cfg.ID)
	if err != nil {
		return nil, fmt.Errorf("moderation runtime credentials: %w", err)
	}
	rt := &ModerationRuntime{
		Region:          cfg.Region,
		EndpointType:    cfg.EndpointType,
		Endpoint:        cfg.Endpoint,
		AccessKeyID:     creds["access_key_id"],
		AccessKeySecret: creds["access_key_secret"],
		ImageService:    cfg.ImageService,
		VideoService:    cfg.VideoService,
		ReviewImage:     cfg.ReviewImage,
		ReviewVideo:     cfg.ReviewVideo,
		MaxFrames:       cfg.MaxFrames,
		FrameInterval:   cfg.FrameInterval,
		OfflineMode:     cfg.OfflineMode,
		PollInterval:    cfg.PollInterval,
		PollTimeout:     cfg.PollTimeout,
		CallbackURL:     cfg.CallbackURL,
		Seed:            cfg.Seed,
		AliyunUID:       cfg.AliyunUID,
	}
	if rt.Region == "" {
		rt.Region = "cn-shanghai"
	}
	if rt.EndpointType == "" {
		rt.EndpointType = "external"
	}
	if rt.ImageService == "" {
		rt.ImageService = "baselineCheck"
	}
	if rt.VideoService == "" {
		rt.VideoService = "videoDetection"
	}
	if rt.PollInterval <= 0 {
		rt.PollInterval = 30
	}
	if rt.PollTimeout <= 0 {
		rt.PollTimeout = 600
	}
	if rt.MaxFrames <= 0 {
		rt.MaxFrames = 10
	}
	if rt.FrameInterval <= 0 {
		rt.FrameInterval = 1
	}
	return rt, nil
}

// Test 测试审核配置连通性：使用配置提交一个图片异步审核测试请求。
func (s *ModerationConfigService) Test(ctx context.Context, id uuid.UUID) error {
	var cfg model.ModerationConfig
	if err := s.db.WithContext(ctx).First(&cfg, "id = ?", id).Error; err != nil {
		return fmt.Errorf("moderation config not found: %w", err)
	}
	creds, err := s.Credentials(ctx, id)
	if err != nil {
		return fmt.Errorf("decrypt credentials: %w", err)
	}
	if creds["access_key_id"] == "" || creds["access_key_secret"] == "" {
		return errors.New("access key id and secret are required")
	}
	region := cfg.Region
	if region == "" {
		region = "cn-shanghai"
	}
	endpointType := cfg.EndpointType
	if endpointType == "" {
		endpointType = "external"
	}
	service := cfg.ImageService
	if service == "" {
		service = "baselineCheck"
	}
	// 创建 CIP 客户端并提交一个测试图片审核任务。
	// 测试图必须公网可达且阿里云后端能下载；不要用 img.alicdn.com/tfs/ 的临时
	// 链接（回源会 404），这里使用阿里云官方文档静态资源（永久稳定）。
	client := moderation.NewAliyunCIPClient(creds["access_key_id"], creds["access_key_secret"], region, endpointType)
	testURL := "https://help-static-aliyun-doc.aliyuncs.com/assets/img/zh-CN/0691919771/CAEQWhiBgMCRgfKawBkiIDdjNGYyYjI4NGFiOTQxOTc5ZWQ5NzJiODMyMDFlMDMw5272737_20250624105943.598.svg"
	reqID, err := client.ImageAsyncSubmit(ctx, service, testURL, "test-connectivity", 0, 0, "", "")
	if err != nil {
		return fmt.Errorf("test request failed: %w\n请检查:\n"+
			"  1. 图片审核服务 (image_service) 是否正确（当前为: %s）——如在阿里云控制台创建了自定义检测服务，请填写自定义服务名\n"+
			"  2. 地域 (region) 是否正确（当前为: %s）——图片审核通用服务仅 上海/北京/杭州/深圳/成都；香港/海外需使用大模型或海外版服务\n"+
			"  3. 测试图片 URL 是否公网可达（阿里云后端能下载）\n"+
			"  4. AccessKey 是否已开通内容安全服务\n"+
			"  常见图片服务名: baselineCheck, baselineCheck_pro, tonalityImprove, aigcCheck, profilePhotoCheck, postImageCheck, advertisingCheck, liveStreamCheck, postImageCheckByVL_cb",
			err, service, region)
	}
	_ = reqID
	return nil
}
