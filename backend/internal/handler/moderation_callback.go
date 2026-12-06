package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/service"
)

// ModerationCallbackHandler 接收阿里云内容安全异步审核结果回调。
// 回调格式：POST 表单 checksum + content（见 moderation/callback.go 注释）。
// 验签通过后，根据 dataId 更新对应资产的审核状态；
// 若 dataId 对应项目直传文件（upload_sessions），则回写会话审核状态（Spec 5.1）。
type ModerationCallbackHandler struct {
	configSvc       *admin.ModerationConfigService
	fsm             *service.ModerationFSM
	onAssetBlocked  func(ctx context.Context, assetID, fileName, reason string) error
	sessionModerate func(ctx context.Context, sessionID uuid.UUID, target string) error
}

func NewModerationCallbackHandler(configSvc *admin.ModerationConfigService, fsm *service.ModerationFSM) *ModerationCallbackHandler {
	return &ModerationCallbackHandler{configSvc: configSvc, fsm: fsm}
}

// SetOnAssetBlocked 设置资产封禁后的回调（如发送邮件通知）。
func (h *ModerationCallbackHandler) SetOnAssetBlocked(fn func(ctx context.Context, assetID, fileName, reason string) error) {
	h.onAssetBlocked = fn
}

// SetUploadSessionModeration 设置项目直传文件审核状态回写（dataId 为 upload_session 时）。
func (h *ModerationCallbackHandler) SetUploadSessionModeration(fn func(ctx context.Context, sessionID uuid.UUID, target string) error) {
	h.sessionModerate = fn
}

func (h *ModerationCallbackHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	checksum := r.PostFormValue("checksum")
	content := r.PostFormValue("content")
	if checksum == "" || content == "" {
		http.Error(w, "missing checksum or content", http.StatusBadRequest)
		return
	}

	// 读取启用配置的 seed + aliyun_uid 用于验签
	rt, err := h.configSvc.Runtime(r.Context())
	if err != nil || rt.AccessKeyID == "" {
		// 未启用审核配置：无回调期望
		http.Error(w, "moderation not configured", http.StatusNotFound)
		return
	}
	if rt.CallbackURL == "" {
		// 配置未使用回调模式，忽略外部推送
		http.Error(w, "callback not configured", http.StatusNotFound)
		return
	}
	// 验签密钥：优先取环境变量（不可经 HTTP 改写），库内配置作为回退
	seed, uid := rt.Seed, rt.AliyunUID
	if v := strings.TrimSpace(os.Getenv("MODERATION_CALLBACK_SEED")); v != "" {
		seed = v
	}
	if v := strings.TrimSpace(os.Getenv("MODERATION_CALLBACK_UID")); v != "" {
		uid = v
	}
	if seed == "" || uid == "" {
		// 未配置验签密钥：拒绝而非静默放行
		http.Error(w, "callback signature key not configured", http.StatusServiceUnavailable)
		return
	}
	if !moderation.VerifyCallbackSignature(uid, seed, checksum, content) {
		log.Printf("moderation callback: checksum verification failed")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	cb, err := moderation.ParseCallbackContent(content)
	if err != nil {
		log.Printf("moderation callback: parse content failed: %v", err)
		http.Error(w, "invalid content", http.StatusBadRequest)
		return
	}
	assetID, err := uuid.Parse(cb.Data.DataId)
	if err != nil {
		log.Printf("moderation callback: invalid data id %q: %v", cb.Data.DataId, err)
		http.Error(w, "invalid data id", http.StatusBadRequest)
		return
	}

	// RiskLevel → 审核状态
	target := service.ModerationPending
	switch moderation.RiskLevelToDecision(cb.Data.RiskLevel) {
	case moderation.DecisionApproved:
		target = service.ModerationApproved
	case moderation.DecisionBlocked:
		target = service.ModerationBlocked
	}

	labels := cb.Labels()
	reason := ""
	if len(labels) > 0 {
		reason = "labels=" + strings.Join(labels, ",")
	}
	if err := h.fsm.Transition(r.Context(), assetID, target, "aliyun-callback", reason); err != nil {
		// dataId 可能对应项目直传文件（upload_session）而非平台资产
		if errors.Is(err, gorm.ErrRecordNotFound) && h.sessionModerate != nil {
			if sErr := h.sessionModerate(r.Context(), assetID, target); sErr == nil {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("ok"))
				return
			}
		}
		// 重复推送/已处于终态：宽容处理，避免阿里云重复推送 16 次
		if !errors.Is(err, service.ErrIllegalModerationTransition) {
			log.Printf("moderation callback: transition failed for asset %s -> %s: %v", assetID, target, err)
			http.Error(w, "transition failed", http.StatusInternalServerError)
			return
		}
		log.Printf("moderation callback: asset %s already in terminal state %s (duplicate push)", assetID, target)
	}

	if target == service.ModerationBlocked && h.onAssetBlocked != nil {
		go func() {
			defer func() { _ = recover() }()
			_ = h.onAssetBlocked(context.Background(), assetID.String(), "", reason)
		}()
	}

	// 阿里云要求返回 200 表示接收成功
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
