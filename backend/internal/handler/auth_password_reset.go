package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
)

type PasswordResetHandler struct {
	emailCode *service.EmailCodeService
	authSvc   *auth.Service
	mailOf    mailProviderResolver
	audit     *audit.Logger
}

// SetAudit 注入审计器：重置密码是安全事件，必须留痕（S-67 点名），
// 记录用户/时间/IP/设备/结果，不写验证码与任何令牌。
func (h *PasswordResetHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

func (h *PasswordResetHandler) reportReset(r *http.Request, userID *uuid.UUID, result string) {
	if h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{
		ActorID:    userID,
		Action:     audit.ActionAuthPasswordReset,
		Resource:   "user",
		ResourceID: userID,
		IPAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
		Metadata:   map[string]interface{}{"result": result, "device": auth.SessionDeviceName(r.UserAgent())},
	})
}

func NewPasswordResetHandler(emailCode *service.EmailCodeService, authSvc *auth.Service, mailOf mailProviderResolver) *PasswordResetHandler {
	return &PasswordResetHandler{emailCode: emailCode, authSvc: authSvc, mailOf: mailOf}
}

// Forgot issues a password-reset verification code to the supplied email and
// always responds OK (to avoid account enumeration). The account-existence
// check happens later in Reset, so no email-address leakage occurs here.
func (h *PasswordResetHandler) Forgot(w http.ResponseWriter, r *http.Request) {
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
	// Always respond OK to avoid account enumeration; the real gate is the
	// email-code verification performed before reset.
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Reset validates the email-code (PurposePassword) and sets a new password,
// invalidating all of the user's existing sessions.
func (h *PasswordResetHandler) Reset(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" || input.Code == "" || input.NewPassword == "" {
		writeAPIError(w, http.StatusBadRequest, "email, code and new_password are required")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	verified, err := h.emailCode.VerifyCode(r.Context(), email, service.PurposePassword, input.Code)
	if err != nil || !verified {
		// 失败也要留痕（审计里只有脱敏账号，不写验证码）。
		h.reportReset(r, nil, "failure")
		writeAPIError(w, http.StatusBadRequest, "无效的验证码或验证码已过期")
		return
	}
	user, findErr := h.authSvc.FindUserByEmail(email)
	if findErr != nil {
		h.reportReset(r, nil, "failure")
		writeAPIError(w, http.StatusBadRequest, "账号不存在")
		return
	}
	if err := h.authSvc.ResetPassword(user.ID, input.NewPassword); err != nil {
		h.reportReset(r, &user.ID, "failure")
		if errors.Is(err, security.ErrWeakPassword) {
			writeAPIError(w, http.StatusBadRequest, "密码不符合要求：至少 10 位，需包含大写字母、小写字母、数字与符号")
			return
		}
		writeAPIError(w, http.StatusBadRequest, "密码重置失败，请稍后重试")
		return
	}
	h.reportReset(r, &user.ID, "success")
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
