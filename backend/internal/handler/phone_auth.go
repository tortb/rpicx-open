package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/sms"
	"gorm.io/gorm"
)

type PhoneProviderResolver func(*http.Request) (sms.Provider, error)
type PhoneAuthHandler struct {
	codes      *service.PhoneCodeService
	provider   PhoneProviderResolver
	authSvc    *auth.Service
	emailCodes *service.EmailCodeService
	mailOf     func(context.Context) (mail.Provider, error)
	challenges MFAChallengeStore
	// report 与密码登录共用同一套防护（Cookie 下发、双键限速、安全事件审计），见 S-44。
	report           *SecurityReporter
	OnUserRegistered func(context.Context, uuid.UUID) error
	// ConsentRequired / ConsentSignup：手机号首次登录即建号，同样要求注册前确认条款并留痕。
	ConsentRequired func(ctx context.Context) bool
	ConsentSignup   func(ctx context.Context, userID uuid.UUID, ip, userAgent, path string) error
}

func NewPhoneAuthHandler(codes *service.PhoneCodeService, provider PhoneProviderResolver, authSvc *auth.Service, emailCodes *service.EmailCodeService, mailOf func(context.Context) (mail.Provider, error)) *PhoneAuthHandler {
	return &PhoneAuthHandler{codes: codes, provider: provider, authSvc: authSvc, emailCodes: emailCodes, mailOf: mailOf}
}

// SetMFAChallengeStore wires the one-time MFA challenge store used to bind the
// second factor to a successful first factor.
func (h *PhoneAuthHandler) SetMFAChallengeStore(store MFAChallengeStore) { h.challenges = store }

// SetSecurityReporter 注入与密码登录一致的安全外壳（限速 + 审计）。
func (h *PhoneAuthHandler) SetSecurityReporter(reporter *SecurityReporter) { h.report = reporter }

func (h *PhoneAuthHandler) SendCode(w http.ResponseWriter, r *http.Request) {
	if h.codes == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone verification unavailable")
		return
	}
	if h.provider == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone login is not enabled")
		return
	}
	provider, err := h.provider(r)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone login is not enabled")
		return
	}
	var input struct {
		Phone string `json:"phone"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.codes.SendCode(r.Context(), input.Phone, clientIP(r), provider); err != nil {
		writeAPIError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *PhoneAuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if h.codes == nil || h.authSvc == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone authentication unavailable")
		return
	}
	if h.provider == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone login is not enabled")
		return
	}
	if _, err := h.provider(r); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "SMS service unavailable")
		return
	}
	var input struct {
		Phone       string `json:"phone"`
		Code        string `json:"code"`
		Email       string `json:"email"`
		EmailCode   string `json:"email_code"`
		Password    string `json:"password"`
		Nickname    string `json:"nickname"`
		AcceptTerms bool   `json:"accept_terms"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || strings.TrimSpace(input.Phone) == "" || input.Code == "" {
		writeAPIError(w, http.StatusBadRequest, "phone and code are required")
		return
	}
	phone := strings.TrimSpace(input.Phone)
	accountKey, ipKey := loginKeys(phone, clientIP(r))
	if h.report != nil && !h.report.loginGuard(r.Context(), accountKey, ipKey) {
		h.report.auditSecurity(r, nil, audit.ActionAuthLoginCode, "locked", map[string]interface{}{"account": throttleAccountHash(phone)})
		writeAPIError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	ok, err := h.codes.ConsumeCode(r.Context(), phone, input.Code)
	if err != nil || !ok {
		if h.report != nil {
			h.report.loginFailure(r.Context(), r, accountKey, ipKey, phone, audit.ActionAuthLoginCode)
		}
		writeAPIError(w, http.StatusBadRequest, "无效的验证码或验证码已过期")
		return
	}
	metadata := sessionMeta(r)
	user, err := h.authSvc.FindUserByPhone(phone)
	if err == nil {
		loggedInUser, pair, loginErr := h.authSvc.LoginExternal(user.ID, metadata)
		if errors.Is(loginErr, auth.ErrMFARequired) {
			challenge, ok := issueMFAChallenge(h.challenges, loggedInUser.ID)
			if !ok {
				writeAPIError(w, http.StatusServiceUnavailable, "MFA verification unavailable")
				return
			}
			writeAPIJSON(w, http.StatusAccepted, map[string]any{"mfa_required": true, "challenge": challenge})
			return
		}
		if loginErr != nil {
			writeAPIError(w, http.StatusForbidden, "登录失败")
			return
		}
		if h.report != nil {
			if !h.report.issueCookies(w, r, &pair) {
				return
			}
			h.report.loginSuccess(r.Context(), r, accountKey, ipKey, &loggedInUser.ID, audit.ActionAuthLoginCode)
		}
		writeAPIJSON(w, http.StatusOK, map[string]any{"user": userResponse(loggedInUser), "tokens": withoutRefresh(pair)})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		internalError(w, r, err)
		return
	}
	if input.Email = strings.TrimSpace(input.Email); input.Email != "" {
		if h.emailCodes == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "email verification unavailable")
			return
		}
		if input.EmailCode == "" {
			writeAPIJSON(w, http.StatusOK, map[string]string{"status": "bind_required"})
			return
		}
		if h.emailCodes == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "email verification unavailable")
			return
		}
		verified, verifyErr := h.emailCodes.VerifyCode(r.Context(), input.Email, service.PurposePhoneBind, input.EmailCode)
		if verifyErr != nil || !verified {
			writeAPIError(w, http.StatusBadRequest, "邮箱验证码无效或已过期")
			return
		}
		target, findErr := h.authSvc.FindUserByEmail(input.Email)
		if findErr != nil {
			writeAPIError(w, http.StatusNotFound, "未找到该邮箱账号")
			return
		}
		if bindErr := h.authSvc.BindPhone(target.ID, phone); bindErr != nil {
			writeAPIError(w, http.StatusConflict, "手机号已绑定其他账号")
			return
		}
		user, pair, loginErr := h.authSvc.LoginExternal(target.ID, metadata)
		if errors.Is(loginErr, auth.ErrMFARequired) {
			challenge, ok := issueMFAChallenge(h.challenges, user.ID)
			if !ok {
				writeAPIError(w, http.StatusServiceUnavailable, "MFA verification unavailable")
				return
			}
			writeAPIJSON(w, http.StatusAccepted, map[string]any{"mfa_required": true, "challenge": challenge})
			return
		}
		if loginErr != nil {
			internalError(w, r, loginErr)
			return
		}
		if h.report != nil {
			if !h.report.issueCookies(w, r, &pair) {
				return
			}
			// 绑定手机号换发会话：单独留痕（S-67 点名绑定手机缺少审计）。
			h.report.auditSecurity(r, &user.ID, audit.ActionAuthPhoneBind, "success")
			h.report.loginSuccess(r.Context(), r, accountKey, ipKey, &user.ID, audit.ActionAuthLoginCode)
		}
		writeAPIJSON(w, http.StatusOK, map[string]any{"user": userResponse(user), "tokens": withoutRefresh(pair)})
		return
	}
	if input.Password == "" || strings.TrimSpace(input.Nickname) == "" {
		writeAPIJSON(w, http.StatusOK, map[string]string{"status": "registration_required"})
		return
	}
	// 走到这里说明要新建账号：与邮箱注册同一口径，确认条款的校验在写库之前。
	if h.ConsentRequired != nil && h.ConsentRequired(r.Context()) && !input.AcceptTerms {
		writeAPIError(w, http.StatusBadRequest, "请先阅读并勾选同意《用户协议》与《隐私政策》")
		return
	}
	user, pair, err := h.authSvc.RegisterPhone(phone, input.Password, strings.TrimSpace(input.Nickname), metadata)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "请设置符合要求的密码（至少 10 位，包含大小写字母、数字与符号）")
		return
	}
	if h.OnUserRegistered != nil {
		_ = h.OnUserRegistered(r.Context(), user.ID)
	}
	if h.ConsentSignup != nil {
		if err := h.ConsentSignup(r.Context(), user.ID, metadata.IPAddress, r.UserAgent(), r.URL.Path); err != nil {
			log.Printf("terms acceptance record failed for phone user %s: %v", user.ID, err)
		}
	}
	if h.report != nil {
		if !h.report.issueCookies(w, r, &pair) {
			return
		}
		h.report.loginSuccess(r.Context(), r, accountKey, ipKey, &user.ID, audit.ActionAuthLoginCode)
	}
	writeAPIJSON(w, http.StatusCreated, map[string]any{"user": userResponse(user), "tokens": withoutRefresh(pair)})
}

func (h *PhoneAuthHandler) SendBindEmailCode(w http.ResponseWriter, r *http.Request) {
	if h.authSvc == nil || h.emailCodes == nil || h.mailOf == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "email verification unavailable")
		return
	}
	if h.provider == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone login is not enabled")
		return
	}
	if _, err := h.provider(r); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "phone login is not enabled")
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || strings.TrimSpace(input.Email) == "" {
		writeAPIError(w, http.StatusBadRequest, "email is required")
		return
	}
	input.Email = strings.TrimSpace(input.Email)
	if user, err := h.authSvc.FindUserByEmail(input.Email); err != nil || user.Phone != nil {
		// 不存在或不可绑定的邮箱与真实发送走同一冷却，避免重发间隔成为枚举 oracle（审查 L5）。
		h.emailCodes.TouchCooldown(r.Context(), input.Email, service.PurposePhoneBind)
		writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	mailer, err := h.mailOf(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "mail service unavailable")
		return
	}
	if err := h.emailCodes.SendCode(r.Context(), input.Email, clientIP(r), service.PurposePhoneBind, mailer, mail.NormalizeLocale(r.Header.Get("Accept-Language"))); err != nil {
		writeAPIError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
