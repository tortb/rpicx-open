package moderation

import (
	"context"
	"errors"
	"io"
)

type Decision string

const (
	DecisionApproved Decision = "approved"
	DecisionReview   Decision = "pending-review"
	DecisionBlocked  Decision = "blocked"
)

type Result struct {
	Decision   Decision `json:"decision"`
	Labels     []string `json:"labels"`
	Confidence float64  `json:"confidence"`
	Provider   string   `json:"provider"`
}
type Provider interface {
	Name() string
	Classify(ctx context.Context, content io.Reader, contentType string) (Result, error)
}

// URLClassifier 是仅支持 URL 输入（如阿里云 green-cip，不支持本地文件/二进制）的
// 审核提供方可选接口。ModerationWorker 检测到该接口时优先用预签名 URL 审核。
// dataID 用于唯一标识业务数据（回调结果中会原样返回，用于关联资产）。
type URLClassifier interface {
	URLClassify(ctx context.Context, url string, dataID string) (Result, error)
}

// VideoURLClassifier 支持通过 URL 进行视频异步审核的提供方可选接口。
// 阿里云 green-cip 的 VideoModeration 仅接受 URL 输入。
type VideoURLClassifier interface {
	VideoURLClassify(ctx context.Context, url string, dataID string) (Result, error)
}

type Service struct {
	providers map[string]Provider
	active    string
}

func NewService(providers []Provider, active string) (*Service, error) {
	if len(providers) == 0 {
		return nil, errors.New("moderation provider is required")
	}
	items := make(map[string]Provider, len(providers))
	for _, provider := range providers {
		if provider == nil || provider.Name() == "" {
			return nil, errors.New("invalid moderation provider")
		}
		items[provider.Name()] = provider
	}
	if _, ok := items[active]; !ok {
		return nil, errors.New("active provider not found")
	}
	return &Service{providers: items, active: active}, nil
}
func (s *Service) SetActive(name string) error {
	if _, ok := s.providers[name]; !ok {
		return errors.New("provider not found")
	}
	s.active = name
	return nil
}
func (s *Service) Classify(ctx context.Context, content io.Reader, contentType string) (Result, error) {
	return s.providers[s.active].Classify(ctx, content, contentType)
}

// SupportsURL 报告当前激活的提供方是否支持图片 URL 输入（如阿里云 green-cip）。
func (s *Service) SupportsURL() bool {
	_, ok := s.providers[s.active].(URLClassifier)
	return ok
}

// URLClassify 委托给当前激活提供方的图片 URL 审核能力。
func (s *Service) URLClassify(ctx context.Context, url string, dataID string) (Result, error) {
	classifier, ok := s.providers[s.active].(URLClassifier)
	if !ok {
		return Result{}, errors.New("active moderation provider does not support url classify")
	}
	return classifier.URLClassify(ctx, url, dataID)
}

// SupportsVideoURL 报告当前激活的提供方是否支持视频 URL 异步审核。
func (s *Service) SupportsVideoURL() bool {
	_, ok := s.providers[s.active].(VideoURLClassifier)
	return ok
}

// VideoURLClassify 委托给当前激活提供方的视频 URL 审核能力。
func (s *Service) VideoURLClassify(ctx context.Context, url string, dataID string) (Result, error) {
	classifier, ok := s.providers[s.active].(VideoURLClassifier)
	if !ok {
		return Result{}, errors.New("active moderation provider does not support video url classify")
	}
	return classifier.VideoURLClassify(ctx, url, dataID)
}
