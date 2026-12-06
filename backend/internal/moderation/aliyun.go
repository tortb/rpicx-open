package moderation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// AliyunProvider 接入阿里云内容安全增强版（green-cip）。
// 使用异步审核接口：图片 ImageAsyncModeration + DescribeImageModerationResult，
// 视频 VideoModeration + VideoModerationResult。
// 阿里云仅支持传入公网 HTTP/HTTPS URL 或 OSS URL，不支持本地文件/二进制。
type AliyunProvider struct {
	cip           *AliyunCIPClient
	imageService  string
	videoService  string
	maxFrames     int
	frameInterval int
	offlineMode   bool
	pollInterval  time.Duration
	pollTimeout   time.Duration
	callbackURL   string
	seed          string
}

// AliyunProviderConfig 阿里云审核提供方配置。
type AliyunProviderConfig struct {
	AccessKeyID     string
	AccessKeySecret string
	Region          string
	EndpointType    string // "external"（外网）或 "vpc"（内网）
	ImageService    string // e.g. "baselineCheck"
	VideoService    string // e.g. "videoDetection"
	MaxFrames       int
	FrameInterval   int
	OfflineMode     bool
	PollInterval    int // 秒
	PollTimeout     int // 秒
	CallbackURL     string
	Seed            string
}

func NewAliyunProvider(cfg AliyunProviderConfig) (*AliyunProvider, error) {
	if cfg.AccessKeyID == "" || cfg.AccessKeySecret == "" {
		return nil, errors.New("aliyun moderation access key id and secret are required")
	}
	if cfg.Region == "" {
		cfg.Region = "cn-shanghai"
	}
	if cfg.EndpointType == "" {
		cfg.EndpointType = "external"
	}
	if cfg.ImageService == "" {
		cfg.ImageService = "baselineCheck"
	}
	if cfg.VideoService == "" {
		cfg.VideoService = "videoDetection"
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 30
	}
	if cfg.PollTimeout <= 0 {
		cfg.PollTimeout = 600
	}
	if cfg.MaxFrames <= 0 {
		cfg.MaxFrames = 10
	}
	if cfg.FrameInterval <= 0 {
		cfg.FrameInterval = 1
	}
	return &AliyunProvider{
		cip:           NewAliyunCIPClient(cfg.AccessKeyID, cfg.AccessKeySecret, cfg.Region, cfg.EndpointType),
		imageService:  cfg.ImageService,
		videoService:  cfg.VideoService,
		maxFrames:     cfg.MaxFrames,
		frameInterval: cfg.FrameInterval,
		offlineMode:   cfg.OfflineMode,
		pollInterval:  time.Duration(cfg.PollInterval) * time.Second,
		pollTimeout:   time.Duration(cfg.PollTimeout) * time.Second,
		callbackURL:   cfg.CallbackURL,
		seed:          cfg.Seed,
	}, nil
}

func (p *AliyunProvider) Name() string { return "aliyun" }

// Classify 阿里云不支持二进制内容，无法用于视频截帧等本地检测，
// 返回 pending-review 交由人工复审，避免检测流程崩溃。
func (p *AliyunProvider) Classify(_ context.Context, _ io.Reader, _ string) (Result, error) {
	return Result{Decision: DecisionReview, Provider: p.Name()}, nil
}

// URLClassify 使用图片异步审核接口审核公网 URL 指向的图片。
// dataID 必须唯一标识业务数据（建议传入资产 ID），回调结果中会原样返回用于关联资产。
func (p *AliyunProvider) URLClassify(ctx context.Context, imageURL string, dataID string) (Result, error) {
	if imageURL == "" {
		return Result{}, errors.New("image url is required")
	}
	if dataID == "" {
		return Result{}, errors.New("data id is required")
	}
	reqID, err := p.cip.ImageAsyncSubmit(ctx, p.imageService, imageURL, dataID, p.maxFrames, p.frameInterval, p.callbackURL, p.seed)
	if err != nil {
		return Result{}, fmt.Errorf("submit image async moderation: %w", err)
	}
	// 如果配置了 callback，提交后直接返回 pending-review（结果由回调处理）
	if p.callbackURL != "" {
		return Result{Decision: DecisionReview, Provider: p.Name(), Labels: []string{"async-callback"}}, nil
	}
	// 轮询结果
	riskLevel, labels, confidence, err := p.cip.PollImageResult(ctx, reqID, p.pollInterval, p.pollTimeout)
	if err != nil {
		return Result{}, fmt.Errorf("poll image result: %w", err)
	}
	return Result{
		Decision:   RiskLevelToDecision(riskLevel),
		Labels:     labels,
		Confidence: confidence,
		Provider:   p.Name(),
	}, nil
}

// VideoURLClassify 使用视频异步审核接口审核公网 URL 指向的视频。
// dataID 必须唯一标识业务数据（建议传入资产 ID），回调结果中会原样返回用于关联资产。
func (p *AliyunProvider) VideoURLClassify(ctx context.Context, videoURL string, dataID string) (Result, error) {
	if videoURL == "" {
		return Result{}, errors.New("video url is required")
	}
	if dataID == "" {
		return Result{}, errors.New("data id is required")
	}
	offline := ""
	if p.offlineMode {
		offline = "true"
	}
	taskID, err := p.cip.VideoAsyncSubmit(ctx, p.videoService, videoURL, dataID, p.callbackURL, p.seed, offline)
	if err != nil {
		return Result{}, fmt.Errorf("submit video async moderation: %w", err)
	}
	// 如果配置了 callback，提交后直接返回 pending-review
	if p.callbackURL != "" {
		return Result{Decision: DecisionReview, Provider: p.Name(), Labels: []string{"async-callback"}}, nil
	}
	// 轮询结果
	riskLevel, labels, confidence, err := p.cip.PollVideoResult(ctx, p.videoService, taskID, p.pollInterval, p.pollTimeout)
	if err != nil {
		return Result{}, fmt.Errorf("poll video result: %w", err)
	}
	return Result{
		Decision:   RiskLevelToDecision(riskLevel),
		Labels:     labels,
		Confidence: confidence,
		Provider:   p.Name(),
	}, nil
}
