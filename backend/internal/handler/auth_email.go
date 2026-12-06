package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/service"
)

// mailProviderResolver resolves the active mail provider at request time so the
// live SMTP configuration (which may change via admin) is always used.
type mailProviderResolver func(ctx context.Context) (mail.Provider, error)

type AuthEmailHandler struct {
	emailCode  *service.EmailCodeService
	authSvc    *auth.Service
	mailOf     mailProviderResolver
	challenges MFAChallengeStore
	// report 让验证码登录与密码登录共用同一套防护：Cookie 下发、双键限速、安全事件审计。
	// S-44 的剩余部分正是「验证码登录入口没有接入这套计数」。
	report *SecurityReporter
}

func NewAuthEmailHandler(emailCode *service.EmailCodeService, authSvc *auth.Service, mailOf mailProviderResolver) *AuthEmailHandler {
	return &AuthEmailHandler{emailCode: emailCode, authSvc: authSvc, mailOf: mailOf}
}

// SetSecurityReporter 注入与密码登录一致的安全外壳（限速 + 审计）。
func (h *AuthEmailHandler) SetSecurityReporter(reporter *SecurityReporter) { h.report = reporter }

// SetMFAChallengeStore wires the one-time MFA challenge store used to bind the
// second factor to a successful first factor.
func (h *AuthEmailHandler) SetMFAChallengeStore(store MFAChallengeStore) { h.challenges = store }

func (h *AuthEmailHandler) SendCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" {
		writeAPIError(w, http.StatusBadRequest, "email is required")
		return
	}
	mailer, err := h.mailOf(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "mail service not configured")
		return
	}
	if err := h.emailCode.SendCode(r.Context(), input.Email, clientIP(r), service.PurposeLogin, mailer, mail.NormalizeLocale(r.Header.Get("Accept-Language"))); err != nil {
		writeAPIError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *AuthEmailHandler) LoginWithCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" || input.Code == "" {
		writeAPIError(w, http.StatusBadRequest, "email and code are required")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	accountKey, ipKey := loginKeys(email, clientIP(r))
	// 与密码登录同口径的锁定判定：命中任一维度即 429，且不透露账号是否存在（S-44）。
	if !h.report.loginGuard(r.Context(), accountKey, ipKey) {
		h.report.auditSecurity(r, nil, audit.ActionAuthLoginCode, "locked", map[string]interface{}{"account": throttleAccountHash(email)})
		writeAPIError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	verified, err := h.emailCode.VerifyCode(r.Context(), input.Email, service.PurposeLogin, input.Code)
	if err != nil || !verified {
		h.report.loginFailure(r.Context(), r, accountKey, ipKey, email, audit.ActionAuthLoginCode)
		writeAPIError(w, http.StatusBadRequest, "无效的验证码或验证码已过期")
		return
	}
	// Unified login-or-register flow: existing user logs in, new user is created.
	user, pair, err := h.authSvc.LoginWithEmail(email, clientIP(r), r.UserAgent())
	if err != nil {
		if errors.Is(err, auth.ErrMFARequired) && user != nil {
			// 与密码登录一致：签发一次性 challenge，前端跳转 2FA 验证页
			challenge, ok := issueMFAChallenge(h.challenges, user.ID)
			if !ok {
				writeAPIError(w, http.StatusServiceUnavailable, "MFA verification unavailable")
				return
			}
			writeAPIJSON(w, http.StatusAccepted, map[string]interface{}{"mfa_required": true, "challenge": challenge})
			return
		}
		if errors.Is(err, auth.ErrInvalidCredentials) {
			// 验证码已通过，账号不存在 → 现场注册一个无密码账号（邮箱验证码登录是免密的）。
			// RegisterAccount 要求密码强度，无密码路径必须走 RegisterExternal；
			// 旧代码在这里调用了会校验密码的 Register，新账号其实一直创建失败。
			nickname := strings.Split(email, "@")[0]
			// 现场注册的来源 IP 必须取自本次请求（统一模块逐跳剥离后的真实客户端），
			// 早先的 RegisterExternal 写死 0.0.0.0，等于这类账号完全没有溯源。
			target, createErr := h.authSvc.RegisterExternal(email, nickname, clientIP(r))
			if errors.Is(createErr, auth.ErrEmailExists) {
				target, createErr = h.authSvc.FindUserByEmail(email)
			}
			if createErr != nil {
				internalError(w, r, createErr)
				return
			}
			pair, err = h.authSvc.IssueSession(target, sessionMeta(r))
			if err != nil {
				internalError(w, r, err)
				return
			}
			user = target
		} else if errors.Is(err, auth.ErrBanned) {
			h.report.auditSecurity(r, nil, audit.ActionAuthLoginCode, "banned", map[string]interface{}{"account": throttleAccountHash(email)})
			writeAPIError(w, http.StatusForbidden, "您的账户已被封禁，请联系管理员")
			return
		} else {
			internalError(w, r, err)
			return
		}
	}
	if !h.report.issueCookies(w, r, &pair) {
		return
	}
	h.report.loginSuccess(r.Context(), r, accountKey, ipKey, &user.ID, audit.ActionAuthLoginCode)
	writeAPIJSON(w, http.StatusOK, loginResponse(user, pair))
}

// Verify only validates the code without creating a session (used by the
// password-reset flow before setting a new password).
func (h *AuthEmailHandler) Verify(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" || input.Code == "" {
		writeAPIError(w, http.StatusBadRequest, "email and code are required")
		return
	}
	verified, err := h.emailCode.VerifyCode(r.Context(), input.Email, service.PurposePassword, input.Code)
	if err != nil || !verified {
		writeAPIError(w, http.StatusBadRequest, "无效的验证码或验证码已过期")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// SendPasswordCode issues a verification code for the password-reset flow.
func (h *AuthEmailHandler) SendPasswordCode(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" {
		writeAPIError(w, http.StatusBadRequest, "email is required")
		return
	}
	mailer, err := h.mailOf(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "mail service not configured")
		return
	}
	if err := h.emailCode.SendCode(r.Context(), input.Email, clientIP(r), service.PurposePassword, mailer, mail.NormalizeLocale(r.Header.Get("Accept-Language"))); err != nil {
		writeAPIError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
