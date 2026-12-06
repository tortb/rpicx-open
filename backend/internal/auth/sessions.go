package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

var ErrSessionNotFound = errors.New("session not found")

type SessionStore interface {
	ListSessions(userID uuid.UUID, now time.Time) ([]model.Session, error)
	RevokeSession(userID, sessionID uuid.UUID, now time.Time) error
	RevokeOtherSessions(userID, currentSessionID uuid.UUID, now time.Time) error
}

type SessionService struct{ store SessionStore }

func NewSessionService(store SessionStore) (*SessionService, error) {
	if store == nil {
		return nil, errors.New("session store is required")
	}
	return &SessionService{store: store}, nil
}

func (s *SessionService) List(userID uuid.UUID, now time.Time) ([]model.Session, error) {
	return s.store.ListSessions(userID, now)
}
func (s *SessionService) Revoke(userID, sessionID uuid.UUID, now time.Time) error {
	return s.store.RevokeSession(userID, sessionID, now)
}
func (s *SessionService) RevokeOthers(userID, currentSessionID uuid.UUID, now time.Time) error {
	return s.store.RevokeOtherSessions(userID, currentSessionID, now)
}

// RevokeAll 吊销该用户的全部会话链，并（由存储实现）递增 token_version
// 使已签发的 Access Token 立即失效。
func (s *SessionService) RevokeAll(userID uuid.UUID, now time.Time) error {
	revoker, ok := s.store.(interface {
		RevokeAllSessions(userID uuid.UUID, now time.Time) error
	})
	if !ok {
		return errors.New("session store does not support revoke-all")
	}
	return revoker.RevokeAllSessions(userID, now)
}

func SessionDeviceName(userAgent string) string {
	if userAgent == "" {
		return "未知设备"
	}
	ua := strings.ToLower(userAgent)
	os := parseOS(ua)
	browser := parseBrowser(ua)
	if browser != "" && os != "" {
		return browser + " on " + os
	}
	if os != "" {
		return os
	}
	if browser != "" {
		return browser
	}
	return "未知设备"
}

func parseOS(ua string) string {
	switch {
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "iphone os"):
		return "iOS"
	case strings.Contains(ua, "ipad"):
		return "iPadOS"
	case strings.Contains(ua, "mac os x") || strings.Contains(ua, "macintosh"):
		return "macOS"
	case strings.Contains(ua, "windows nt 10"):
		return "Windows 10"
	case strings.Contains(ua, "windows nt 6.3"):
		return "Windows 8.1"
	case strings.Contains(ua, "windows nt 6.2"):
		return "Windows 8"
	case strings.Contains(ua, "windows nt 6.1"):
		return "Windows 7"
	case strings.Contains(ua, "windows"):
		return "Windows"
	case strings.Contains(ua, "android"):
		return "Android"
	case strings.Contains(ua, "linux") && !strings.Contains(ua, "android"):
		return "Linux"
	case strings.Contains(ua, "cros"):
		return "ChromeOS"
	default:
		return ""
	}
}

func parseBrowser(ua string) string {
	// Edge 要在 Chrome 之前检测（Edge UA 包含 "edg/" 和 "chrome/"）
	if strings.Contains(ua, "edg/") {
		return "Edge"
	}
	if strings.Contains(ua, "opr/") || strings.Contains(ua, "opera") {
		return "Opera"
	}
	// Chrome 要在 Safari 之前（Chrome UA 也包含 "safari/"）
	if strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/") {
		return "Chrome"
	}
	if strings.Contains(ua, "firefox/") || strings.Contains(ua, "fxios/") {
		return "Firefox"
	}
	if strings.Contains(ua, "safari/") && !strings.Contains(ua, "chrome") {
		return "Safari"
	}
	return ""
}

// NormalizeIP 清洗会话/审计/注册来源里的 IP，使其可安全写入 inet 列。
//
// 实现已收敛到 internal/security（全仓库唯一的 IP 清洗点），这里只保留历史导出名
// 以免调用点散落各自的清洗逻辑：非法或空值统一回退 security.UnknownIP（0.0.0.0），
// 因为 PostgreSQL 的 inet 不接受空串，写空串会让整条 INSERT 失败。
// 注意：调用方应先经 security.ClientIP 逐跳剥离得到真实客户端 IP，而不是把
// RemoteAddr 或客户端可伪造的转发头直接传进来。
func NormalizeIP(raw string) string {
	return security.NormalizeIPForStore(raw)
}
