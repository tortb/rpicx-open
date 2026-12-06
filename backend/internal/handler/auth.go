package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/apierr"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type LoginThrottle interface {
	Allow(context.Context, string) bool
	RecordFailure(context.Context, string)
	Reset(context.Context, string)
}

// securityReporter 是三类登录入口（密码 / 邮箱验证码 / 手机验证码）共用的安全外壳：
// 下发会话 Cookie、写安全事件审计、按「账号 + 账号×IP」双键限速。
// 收口在这里，是为了让任何登录方式的防护行为完全一致（Spec 12 §5.1、S-44）。
type SecurityReporter struct {
	service  *auth.Service
	throttle LoginThrottle
	audit    *audit.Logger
}

type AuthHandler struct {
	// SecurityReporter 以指针共享给验证码登录等入口，
	// 使它们与密码登录共用同一份限速/审计/Cookie 下发能力（Spec 12 §5.1）。
	*SecurityReporter
	challenges MFAChallengeStore
	// OnUserRegistered 用户注册成功后的回调，用于授予默认容量等操作。
	OnUserRegistered func(ctx context.Context, userID uuid.UUID) error
	// ConsentRequired 判断当前实例是否已发布「注册时必须确认」的条款。
	// ConsentSignup 在注册成功后写入同意留痕（IP / UA / 路径由服务端采集）。
	ConsentRequired func(ctx context.Context) bool
	ConsentSignup   func(ctx context.Context, userID uuid.UUID, ip, userAgent, path string) error
}

// SetAudit wires an audit logger so successful authentication events are
// recorded with actor/IP/UA (BE-9.6).
func (h *AuthHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

// SetMFAChallengeStore wires the one-time MFA challenge store used to bind the
// second factor to a successful first factor.
func (h *AuthHandler) SetMFAChallengeStore(store MFAChallengeStore) { h.challenges = store }

type localLoginThrottle struct{ value *middleware.LoginThrottle }

func (t localLoginThrottle) Allow(_ context.Context, key string) bool    { return t.value.Allow(key) }
func (t localLoginThrottle) RecordFailure(_ context.Context, key string) { t.value.RecordFailure(key) }
func (t localLoginThrottle) Reset(_ context.Context, key string)         { t.value.Reset(key) }
func NewAuthHandler(service *auth.Service, throttles ...*middleware.LoginThrottle) *AuthHandler {
	var throttle LoginThrottle
	if len(throttles) > 0 {
		throttle = localLoginThrottle{value: throttles[0]}
	}
	return &AuthHandler{SecurityReporter: &SecurityReporter{service: service, throttle: throttle}}
}

// sessionMeta 从请求里抽出设备信息，登录/刷新各处共用同一份口径。
func sessionMeta(r *http.Request) auth.SessionMetadata {
	return auth.SessionMetadata{
		DeviceName: auth.SessionDeviceName(r.UserAgent()),
		UserAgent:  r.UserAgent(),
		IPAddress:  auth.NormalizeIP(clientIP(r)),
	}
}

// issueCookies 把新会话链的 refresh token 与 CSRF 双重提交值写进响应 Cookie。
// 失败即返回 false：宁可不发令牌，也不发一个 JS 可读的长期凭据。
func (s *SecurityReporter) issueCookies(w http.ResponseWriter, r *http.Request, pair *auth.TokenPair) bool {
	if err := s.service.IssueCookies(w, r, *pair); err != nil {
		if errors.Is(err, auth.ErrInsecureAuthRequest) {
			writeError(w, http.StatusInternalServerError, "认证需要 HTTPS，请联系管理员检查部署")
		} else {
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return false
	}
	return true
}

// clearCookies 在吊销会话后清凭据。
func (s *SecurityReporter) clearCookies(w http.ResponseWriter, r *http.Request) bool {
	if err := s.service.ClearCookies(w, r); err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return false
	}
	return true
}

// loginKeys 给出「账号」与「账号×IP」两个限速键（S-44 批次 25 的口径）：
// 只用含 IP 的键时，代理池每个 IP 都能重置到阈值，密码喷洒实际不封顶。
func loginKeys(identifier, ip string) (accountKey, ipKey string) {
	accountKey = "login:account:" + strings.ToLower(strings.TrimSpace(identifier))
	return accountKey, accountKey + "|" + ip
}

// loginGuard 判断该账号/该来源是否已被锁定。
func (s *SecurityReporter) loginGuard(ctx context.Context, accountKey, ipKey string) bool {
	if s.throttle == nil {
		return true
	}
	return s.throttle.Allow(ctx, accountKey) && s.throttle.Allow(ctx, ipKey)
}

// loginFailure 记录一次失败（双键同记），并把事件写进审计。
// identifier 只以哈希入档：失败日志长期留存，写邮箱/手机号明文等于把 PII 塞进日志。
func (s *SecurityReporter) loginFailure(ctx context.Context, r *http.Request, accountKey, ipKey, identifier, action string) {
	if s.throttle != nil {
		s.throttle.RecordFailure(ctx, accountKey)
		s.throttle.RecordFailure(ctx, ipKey)
	}
	s.auditSecurity(r, nil, action, "failure", map[string]interface{}{"account": throttleAccountHash(identifier)})
}

// loginSuccess 清空失败计数并留痕。
func (s *SecurityReporter) loginSuccess(ctx context.Context, r *http.Request, accountKey, ipKey string, userID *uuid.UUID, action string) {
	if s.throttle != nil {
		s.throttle.Reset(ctx, accountKey)
		s.throttle.Reset(ctx, ipKey)
	}
	s.auditSecurity(r, userID, action, "success")
}

// throttleAccountHash 给账号取一个不可逆的短标识用于审计。
func throttleAccountHash(identifier string) string {
	normalized := strings.ToLower(strings.TrimSpace(identifier))
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:8])
}

// auditSecurity 统一写安全事件（S-67）。只记录用户/时间/IP/设备/结果，
// 绝不写密码、验证码或任何令牌。
func (s *SecurityReporter) auditSecurity(r *http.Request, userID *uuid.UUID, action, result string, extra ...map[string]interface{}) {
	if s.audit == nil {
		return
	}
	metadata := map[string]interface{}{"result": result, "device": auth.SessionDeviceName(r.UserAgent())}
	for _, fields := range extra {
		for key, value := range fields {
			metadata[key] = value
		}
	}
	_ = s.audit.Log(r.Context(), audit.Entry{
		ActorID:    userID,
		Action:     action,
		Resource:   "user",
		ResourceID: userID,
		IPAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
		Metadata:   metadata,
	})
}

// loginResponse 组装登录类响应：令牌里**不含** refresh token（它只在 Cookie 里），
// CSRF 值可以公开给前端，由它回填进 X-CSRF-Token 头。
func loginResponse(user *model.User, pair auth.TokenPair) map[string]interface{} {
	public := pair
	public.RefreshToken = ""
	return map[string]interface{}{"user": userResponse(user), "tokens": public}
}

// Register 公开注册：不签发任何令牌，响应体在「邮箱已存在」与「新注册」两条路径上完全一致。

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		Nickname    string `json:"nickname"`
		AcceptTerms bool   `json:"accept_terms"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	throttleKey := "register:ip:" + clientIP(r)
	if h.throttle != nil && !h.throttle.Allow(r.Context(), throttleKey) {
		writeError(w, http.StatusTooManyRequests, "too many registration attempts")
		return
	}
	// 注册前必须确认条款：这一校验放在任何账号查询与写库之前，因此对「邮箱已存在」与
	// 「邮箱不存在」两条路径返回完全相同，不引入账号枚举信号。
	if h.ConsentRequired != nil && h.ConsentRequired(r.Context()) && !input.AcceptTerms {
		writeError(w, http.StatusBadRequest, "请先阅读并勾选同意《用户协议》与《隐私政策》")
		return
	}
	user, err := h.service.RegisterAccount(input.Email, input.Password, input.Nickname, auth.SessionMetadata{DeviceName: auth.SessionDeviceName(r.UserAgent()), UserAgent: r.UserAgent(), IPAddress: auth.NormalizeIP(clientIP(r))})
	if err != nil {
		// 注册校验失败仍返回 400，便于用户修正输入；该分支不泄露邮箱是否已存在。
		if errors.Is(err, auth.ErrInvalidCredentials) {
			if h.throttle != nil {
				h.throttle.RecordFailure(r.Context(), throttleKey)
			}
			writeError(w, http.StatusBadRequest, "邮箱或密码不符合要求：密码需至少 10 位，并包含大写字母、小写字母、数字与符号")
			return
		}
		if !errors.Is(err, auth.ErrEmailExists) {
			if h.throttle != nil {
				h.throttle.RecordFailure(r.Context(), throttleKey)
			}
			// 不记录邮箱：注册日志会长期留存，避免写入 PII（安全审查问题 16）。
			log.Printf("register failed: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		// 邮箱已存在：与注册成功返回**完全相同**的响应与限流状态，避免账号枚举。
		if h.throttle != nil {
			h.throttle.Reset(r.Context(), throttleKey)
		}
		writeJSON(w, http.StatusCreated, registerAcceptedResponse)
		return
	}
	if h.throttle != nil {
		h.throttle.Reset(r.Context(), throttleKey)
	}
	// 注册后回调：授予默认容量等
	if h.OnUserRegistered != nil {
		if err := h.OnUserRegistered(r.Context(), user.ID); err != nil {
			log.Printf("post-register hook failed for user %s: %v", user.ID, err)
		}
	}
	// 同意留痕写失败不阻断注册：没有留痕的用户下次进入控制台会被待确认清单要求重新确认。
	if h.ConsentSignup != nil {
		if err := h.ConsentSignup(r.Context(), user.ID, auth.NormalizeIP(clientIP(r)), r.UserAgent(), r.URL.Path); err != nil {
			log.Printf("terms acceptance record failed for user %s: %v", user.ID, err)
		}
	}
	writeJSON(w, http.StatusCreated, registerAcceptedResponse)
}

// registerAcceptedResponse 是注册接口唯一的中性响应体：无论邮箱是否已注册都返回它，
// 且不包含令牌（用户需手动登录），从而彻底消除账号枚举。
var registerAcceptedResponse = map[string]string{"status": "ok", "message": "注册成功，请使用该邮箱登录"}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	// S-44：锁定判定同时按「账号」与「账号+来源 IP」两个维度。只用含 IP 的键时，
	// 代理池/分布式来源每个 IP 都能重置到 5 次，密码喷洒实际不封顶；账号维度与
	// MFA 路径（mfa:user:）同口径 —— 限的是被攻击的身份，不是攻击者的出口。
	accountKey := "login:account:" + strings.ToLower(strings.TrimSpace(input.Email))
	ipKey := accountKey + "|" + clientIP(r)

	if h.throttle != nil && (!h.throttle.Allow(r.Context(), accountKey) || !h.throttle.Allow(r.Context(), ipKey)) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	user, pair, err := h.service.LoginWithMetadata(input.Email, input.Password, sessionMeta(r))
	if err != nil {
		if errors.Is(err, auth.ErrMFARequired) && user != nil {
			challenge, ok := issueMFAChallenge(h.challenges, user.ID)
			if !ok {
				writeError(w, http.StatusServiceUnavailable, "MFA verification unavailable")
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]interface{}{"mfa_required": true, "challenge": challenge})
			return
		}
		if errors.Is(err, auth.ErrBanned) {
			h.auditSecurity(r, nil, audit.ActionAuthLogin, "banned", map[string]interface{}{"account": throttleAccountHash(input.Email)})
			writeError(w, http.StatusForbidden, "您的账户已被封禁，请联系管理员")
			return
		}
		if errors.Is(err, auth.ErrInvalidCredentials) {
			if h.throttle != nil {
				h.throttle.RecordFailure(r.Context(), accountKey)
				h.throttle.RecordFailure(r.Context(), ipKey)
			}
			// 失败也留痕（S-67）：审计里只有账号哈希，不写邮箱明文与密码。
			h.auditSecurity(r, nil, audit.ActionAuthLogin, "failure", map[string]interface{}{"account": throttleAccountHash(input.Email), "reason": "invalid_credentials"})
			writeError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if h.throttle != nil {
		h.throttle.Reset(r.Context(), accountKey)
		h.throttle.Reset(r.Context(), ipKey)
	}
	if !h.issueCookies(w, r, &pair) {
		return
	}
	h.auditSecurity(r, &user.ID, audit.ActionAuthLogin, "success")
	writeJSON(w, http.StatusOK, loginResponse(user, pair))
}

func (h *AuthHandler) VerifyMFA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	ipKey := "mfa:ip:" + clientIP(r)
	if h.throttle != nil && !h.throttle.Allow(r.Context(), ipKey) {
		writeError(w, http.StatusTooManyRequests, "too many MFA attempts")
		return
	}
	// 强制要求一次性 challenge：仅凭 user_id 无法通过第二因素（防 MFA 降级）。
	if h.challenges == nil {
		writeError(w, http.StatusServiceUnavailable, "MFA verification unavailable")
		return
	}
	userID, err := h.challenges.ConsumeChallenge(strings.TrimSpace(input.Challenge))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired MFA challenge")
		return
	}
	userKey := "mfa:user:" + userID.String()
	if h.throttle != nil && !h.throttle.Allow(r.Context(), userKey) {
		writeError(w, http.StatusTooManyRequests, "too many MFA attempts")
		return
	}
	user, pair, err := h.service.VerifyMFAAndIssue(userID, strings.TrimSpace(input.Code), sessionMeta(r))
	if err != nil {
		if errors.Is(err, auth.ErrInvalidMFA) {
			if h.throttle != nil {
				h.throttle.RecordFailure(r.Context(), userKey)
				h.throttle.RecordFailure(r.Context(), ipKey)
			}
			h.auditSecurity(r, &userID, audit.ActionAuthMFA, "failure")
			writeError(w, http.StatusUnauthorized, "invalid MFA code")
		} else if errors.Is(err, auth.ErrBanned) {
			h.auditSecurity(r, &userID, audit.ActionAuthMFA, "banned")
			writeError(w, http.StatusForbidden, "您的账户已被封禁，请联系管理员")
		} else {
			writeError(w, http.StatusUnauthorized, "MFA verification failed")
		}
		return
	}
	if h.throttle != nil {
		h.throttle.Reset(r.Context(), userKey)
		h.throttle.Reset(r.Context(), ipKey)
	}
	if !h.issueCookies(w, r, &pair) {
		return
	}
	h.auditSecurity(r, &userID, audit.ActionAuthMFA, "success")
	writeJSON(w, http.StatusOK, loginResponse(user, pair))
}

// Refresh 用 Cookie 里的 HttpOnly 长期凭据换发新的 Access Token（Spec 12 §3）。
// 请求体里不再有 refresh_token：它由浏览器自动附带、JS 读不到（S-30）。
// 本端点必须在 CookieCSRFGuard 之后，否则跨站请求可以白拿令牌。
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	raw, ok := h.service.RefreshTokenFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	user, pair, err := h.service.Refresh(raw, sessionMeta(r))
	if err != nil {
		if errors.Is(err, auth.ErrRefreshReused) {
			// 整条链已吊销：清掉 Cookie，客户端不会再拿被盗凭据反复试探。
			_ = h.service.ClearCookies(w, r)
			writeError(w, http.StatusUnauthorized, "refresh token reused")
			return
		}
		if errors.Is(err, auth.ErrBanned) {
			writeError(w, http.StatusForbidden, "您的账户已被封禁，请联系管理员")
			return
		}
		_ = h.service.ClearCookies(w, r)
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if !h.issueCookies(w, r, &pair) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"user": userResponse(user), "tokens": withoutRefresh(pair)})
}

// LegacyMigrate 是一次性换取旧 localStorage 凭据的平滑迁移端点（Spec 12 §7）。
// 有截止时间（AUTH_LEGACY_MIGRATION_UNTIL），过期后连同本 handler 一起删除。
func (h *AuthHandler) LegacyMigrate(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	user, pair, err := h.service.LegacyMigrate(strings.TrimSpace(input.RefreshToken), sessionMeta(r))
	if err != nil {
		h.auditSecurity(r, nil, audit.ActionAuthLegacyMigrate, "failure")
		if errors.Is(err, auth.ErrBanned) {
			writeError(w, http.StatusForbidden, "您的账户已被封禁，请联系管理员")
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if !h.issueCookies(w, r, &pair) {
		return
	}
	h.auditSecurity(r, &user.ID, audit.ActionAuthLegacyMigrate, "success")
	writeJSON(w, http.StatusOK, map[string]interface{}{"user": userResponse(user), "tokens": withoutRefresh(pair)})
}

// withoutRefresh 把即将写进 Cookie 的长期凭据从响应体里摘掉，
// 前端因此不可能把它存进任何浏览器存储。
func withoutRefresh(pair auth.TokenPair) auth.TokenPair {
	pair.RefreshToken = ""
	return pair
}

// Logout 登出：服务端吊销本条会话链 + 清除 Cookie。
// 优先用 Access Token 识别身份；access 过期时退回 Cookie 里的长期凭据，
// 这样「过期了也能干净登出」不再需要先刷新一次。
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var input struct {
		SessionID string `json:"session_id"`
		All       bool   `json:"all"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, &input); err != nil {
			return // decodeJSON 已写出错误响应
		}
	}
	userID, ok := middleware.UserID(r)
	sessionID := uuid.Nil
	if ok {
		if !input.All && strings.TrimSpace(input.SessionID) != "" {
			parsed, err := uuid.Parse(strings.TrimSpace(input.SessionID))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid session id")
				return
			}
			sessionID = parsed
		}
	} else {
		var cookieUser uuid.UUID
		cookieUser, cookieSessionID, cookieOK := h.service.SessionFromRefreshCookie(r)
		if !cookieOK {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		userID = cookieUser
		// 无 Access Token 时也尊重 all 语义：refresh Cookie 足以证明身份，
		// 「退出全部设备」不应因 access 过期而退化成单设备登出。
		if !input.All {
			sessionID = cookieSessionID
		}
	}
	if err := h.service.Logout(userID, sessionID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 会话本就不存在（重复登出）：仍要清 Cookie，前端才算干净退出。
			_ = h.service.ClearCookies(w, r)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if err := h.service.ClearCookies(w, r); err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	// 会话吊销在此接入 ActionSessionRevoke（S-67 点名：该常量此前零调用点）。
	if sessionID != uuid.Nil {
		h.auditSecurity(r, &userID, audit.ActionSessionRevoke, "success", map[string]interface{}{"session_id": sessionID.String(), "scope": "current"})
	} else {
		h.auditSecurity(r, &userID, audit.ActionSessionRevoke, "success", map[string]interface{}{"scope": "all"})
	}
	h.auditSecurity(r, &userID, audit.ActionAuthLogout, "success")
	w.WriteHeader(http.StatusNoContent)
}

// ChangePassword updates the caller's password after verifying the current
// one. All other sessions are invalidated as part of the change.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	if err := h.service.ChangePassword(userID, input.CurrentPassword, input.NewPassword); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeError(w, http.StatusBadRequest, "当前密码不正确")
			return
		}
		if errors.Is(err, security.ErrWeakPassword) {
			writeError(w, http.StatusBadRequest, "密码不符合要求：至少 10 位，需包含大写字母、小写字母、数字与符号")
			return
		}
		writeError(w, http.StatusBadRequest, "新密码不符合要求，请重试")
		return
	}
	if h.audit != nil {
		_ = h.audit.Log(r.Context(), audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionAuthPasswordChange,
			Resource:   "user",
			ResourceID: &userID,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target interface{}) error {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return errors.New("empty body")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeErrorWithCode(w, status, apierr.CodeForStatus(status), message)
}

// writeErrorWithCode 沿用 {"error": ...} 外壳（历史契约，前端两个字段都读），
// 但补上稳定的 error_code：裸状态码会让前端把「容量已满」也翻译成「没有权限执行该操作」。
func writeErrorWithCode(w http.ResponseWriter, status, code int, message string) {
	writeJSON(w, status, map[string]string{"error": message, "error_code": apierr.CodeString(code)})
}

// clientIP 解析客户端 IP，委托 security.ClientIP（信任模型见该函数注释）。
func clientIP(r *http.Request) string {
	return security.ClientIP(r)
}

func userResponse(user *model.User) map[string]string {
	return map[string]string{"id": user.ID.String(), "email": user.Email, "nickname": user.Nickname}
}
