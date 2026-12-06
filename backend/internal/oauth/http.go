package oauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	uuid "github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
)

// OAuth state 与发起授权的浏览器绑定（审查 M9）：Begin 时写入一次性 Cookie，
// Callback 时比对，防止攻击者把自建流程的 code/state 注入受害者的浏览器完成登录 CSRF。
// 与 auth Cookie 同样区分安全/开发两种命名（`__Host-` 前缀要求 Secure + Path=/ + 无 Domain）。
const (
	oauthStateCookieName      = "__Host-rpicx_oauth_state"
	oauthStateCookieNamePlain = "rpicx_oauth_state"
	oauthStateCookieTTL       = 10 * time.Minute
)

type Provider interface {
	Begin(StateStore) (Authorization, error)
}
type CallbackProvider interface {
	ProviderCallback(context.Context, StateStore, string, string) (ExternalIdentity, error)
}
type GithubAdapter struct{ Provider *GitHubProvider }

func (a GithubAdapter) Begin(s StateStore) (Authorization, error) { return a.Provider.Begin(s) }
func (a GithubAdapter) ProviderCallback(ctx context.Context, s StateStore, state, code string) (ExternalIdentity, error) {
	return a.Provider.Callback(ctx, s, state, code)
}

type GoogleAdapter struct{ Provider *GoogleProvider }

func (a GoogleAdapter) Begin(s StateStore) (Authorization, error) { return a.Provider.Begin(s) }
func (a GoogleAdapter) ProviderCallback(ctx context.Context, s StateStore, state, code string) (ExternalIdentity, error) {
	identity, err := a.Provider.Callback(ctx, s, state, code)
	return ExternalIdentity{Provider: "google", ProviderID: identity.ProviderID, Email: identity.Email, Name: identity.Name, AvatarURL: identity.AvatarURL, EmailVerified: identity.EmailVerified}, err
}

type WeChatAdapter struct{ Provider *WeChatProvider }

func (a WeChatAdapter) Begin(s StateStore) (Authorization, error) { return a.Provider.Begin(s) }
func (a WeChatAdapter) ProviderCallback(ctx context.Context, s StateStore, state, code string) (ExternalIdentity, error) {
	return a.Provider.Callback(ctx, s, state, code)
}

type QQAdapter struct{ Provider *QQProvider }

func (a QQAdapter) Begin(s StateStore) (Authorization, error) { return a.Provider.Begin(s) }
func (a QQAdapter) ProviderCallback(ctx context.Context, s StateStore, state, code string) (ExternalIdentity, error) {
	return a.Provider.Callback(ctx, s, state, code)
}

type OAuthHandler struct {
	runtime         *Runtime
	github          Provider
	githubCallback  CallbackProvider
	google          Provider
	googleCallback  CallbackProvider
	states          StateStore
	links           AccountLinkStore
	auth            *auth.Service
	phoneAvailable  func(context.Context) bool
	sessionMetadata func(*http.Request) auth.SessionMetadata
	challenges      MFAChallengeStore
	linkIntents     LinkIntentStore
	pending         PendingIdentityStore
	tickets         LoginTicketStore
	emailCodes      *service.EmailCodeService
	// OnUserRegistered is invoked after a brand-new account is provisioned via
	// a first-time OAuth login (e.g. granting the default storage capacity).
	OnUserRegistered func(context.Context, uuid.UUID) error
	// FrontendBaseURL is where the OAuth callback redirects the browser after a
	// successful login (e.g. "http://localhost:3000"). The tokens are NOT placed
	// in the URL; a one-time ticket is passed instead and exchanged by the
	// frontend /auth/callback page for the actual tokens.
	FrontendBaseURL string
}

func NewOAuthHandler(github Provider, githubCallback CallbackProvider, google Provider, googleCallback CallbackProvider, states StateStore, links AccountLinkStore, authService *auth.Service) *OAuthHandler {
	return &OAuthHandler{runtime: nil, github: github, githubCallback: githubCallback, google: google, googleCallback: googleCallback, states: states, links: links, auth: authService, sessionMetadata: func(r *http.Request) auth.SessionMetadata {
		return auth.SessionMetadata{DeviceName: auth.SessionDeviceName(r.UserAgent()), UserAgent: r.UserAgent(), IPAddress: auth.NormalizeIP(security.ClientIP(r))}
	}}
}

// clientIP 取当前请求解析后的真实客户端 IP（统一走 security.ClientIP 的逐跳剥离），
// 供 OAuth 现场注册写 register_ip 用；不能写死占位值，否则第三方注册完全没有溯源。
func (h *OAuthHandler) clientIP(r *http.Request) string {
	if h.sessionMetadata == nil {
		return security.NormalizeIPForStore(security.ClientIP(r))
	}
	return h.sessionMetadata(r).IPAddress
}

func (h *OAuthHandler) SetChallengeStore(store MFAChallengeStore) { h.challenges = store }

// setStateCookie 把本次授权的 state 写进浏览器 Cookie（HttpOnly），供回调时比对来源。
func (h *OAuthHandler) setStateCookie(w http.ResponseWriter, r *http.Request, state string) {
	secure := auth.RequestIsSecure(r)
	name := oauthStateCookieName
	if !secure {
		name = oauthStateCookieNamePlain
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    state,
		Path:     "/",
		MaxAge:   int(oauthStateCookieTTL.Seconds()),
		Secure:   secure,
		HttpOnly: true,
		// 回调是从第三方站点发起的顶层 GET 导航，Lax 才会带上该 Cookie。
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *OAuthHandler) clearStateCookie(w http.ResponseWriter, r *http.Request) {
	secure := auth.RequestIsSecure(r)
	for _, name := range []string{oauthStateCookieName, oauthStateCookieNamePlain} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
}

// verifyStateCookie 比对回调 state 与 Begin 时写入浏览器的 Cookie 值，
// 不匹配或缺失一律拒绝（审查 M9：state 只证明服务端签发过，不证明是本浏览器发起的）。
func (h *OAuthHandler) verifyStateCookie(w http.ResponseWriter, r *http.Request, state string) bool {
	if strings.TrimSpace(state) == "" {
		return false
	}
	for _, name := range []string{oauthStateCookieName, oauthStateCookieNamePlain} {
		cookie, err := r.Cookie(name)
		if err != nil || cookie.Value == "" {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
			return false
		}
		h.clearStateCookie(w, r)
		return true
	}
	return false
}

func (h *OAuthHandler) SetPhoneAvailability(check func(context.Context) bool) {
	h.phoneAvailable = check
}
func (h *OAuthHandler) SetRuntime(runtime *Runtime)          { h.runtime = runtime }
func (h *OAuthHandler) SetLinkIntents(store LinkIntentStore) { h.linkIntents = store }
func (h *OAuthHandler) SetPendingIdentities(store PendingIdentityStore) {
	h.pending = store
}
func (h *OAuthHandler) SetLoginTickets(store LoginTicketStore)        { h.tickets = store }
func (h *OAuthHandler) SetEmailCodes(codes *service.EmailCodeService) { h.emailCodes = codes }
func (h *OAuthHandler) Status() Status {
	_, githubCallback := h.provider("github")
	_, googleCallback := h.provider("google")
	_, wechatCallback := h.provider("wechat")
	_, qqCallback := h.provider("qq")
	return Status{GitHub: githubCallback != nil, Google: googleCallback != nil, WeChat: wechatCallback != nil, QQ: qqCallback != nil}
}
func (h *OAuthHandler) StatusHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOAuthJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeOAuthJSON(w, http.StatusOK, h.Status())
}

// LinkedIdentities returns the list of external identities linked to the
// authenticated user. Used by the security settings page to show and manage
// connected OAuth providers.
func (h *OAuthHandler) LinkedIdentities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOAuthJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	identities, err := h.links.ListIdentities(userID)
	if err != nil {
		writeOAuthJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list identities"})
		return
	}
	type identityResp struct {
		Provider   string `json:"provider"`
		ProviderID string `json:"provider_id"`
		Email      string `json:"email"`
	}
	out := make([]identityResp, 0, len(identities))
	for _, id := range identities {
		out = append(out, identityResp{Provider: id.Provider, ProviderID: id.ProviderID, Email: id.Email})
	}
	writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"identities": out})
}

// UnlinkIdentity removes an external identity binding from the authenticated
// user. Refuses if it would leave the user with no login method.
func (h *OAuthHandler) UnlinkIdentity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOAuthJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var input struct {
		Provider   string `json:"provider"`
		ProviderID string `json:"provider_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Provider == "" || input.ProviderID == "" {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "provider and provider_id are required"})
		return
	}
	if err := UnlinkExternalIdentity(h.links, userID, input.Provider, input.ProviderID); err != nil {
		if errors.Is(err, ErrLastLoginMethod) {
			writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "至少保留一种登录方式"})
			return
		}
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "解绑失败"})
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Methods returns the list of login methods currently enabled, used by the
// frontend to render the login page dynamically (BE-20.9). Password and
// email-code are always available; GitHub/Google depend on admin config.
func (h *OAuthHandler) Methods(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOAuthJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	status := h.Status()
	methods := []string{"password", "email"}
	if status.GitHub {
		methods = append(methods, "github")
	}
	if status.Google {
		methods = append(methods, "google")
	}
	if status.WeChat {
		methods = append(methods, "wechat")
	}
	if status.QQ {
		methods = append(methods, "qq")
	}
	if h.phoneAvailable != nil && h.phoneAvailable(r.Context()) {
		methods = append(methods, "phone")
	}
	writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"methods": methods})
}
func (h *OAuthHandler) provider(name string) (Provider, CallbackProvider) {
	if h.runtime != nil {
		return h.runtime.Provider(name)
	}
	switch name {
	case "github":
		return h.github, h.githubCallback
	case "google":
		return h.google, h.googleCallback
	}
	return nil, nil
}

func (h *OAuthHandler) VerifyMFA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.challenges == nil || h.auth == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var input struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	userID, err := h.challenges.ConsumeChallenge(input.Challenge)
	if err != nil {
		http.Error(w, "invalid challenge", http.StatusUnauthorized)
		return
	}
	user, pair, err := h.auth.VerifyMFAAndIssue(userID, input.Code, h.sessionMetadata(r))
	if err != nil {
		http.Error(w, "invalid MFA code", http.StatusUnauthorized)
		return
	}
	// 与密码登录一致：长期凭据只进 HttpOnly Cookie，响应体只给短期令牌（审查 M8）。
	if err := h.auth.IssueCookies(w, r, pair); err != nil {
		http.Error(w, "oauth login failed", http.StatusInternalServerError)
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"user_id": user.ID, "tokens": pair.WithoutRefresh()})
}

func (h *OAuthHandler) BeginGitHub(w http.ResponseWriter, r *http.Request) {
	provider, _ := h.provider("github")
	h.begin(w, r, provider)
}
func (h *OAuthHandler) BeginGoogle(w http.ResponseWriter, r *http.Request) {
	provider, _ := h.provider("google")
	h.begin(w, r, provider)
}
func (h *OAuthHandler) BeginWeChat(w http.ResponseWriter, r *http.Request) {
	provider, _ := h.provider("wechat")
	h.begin(w, r, provider)
}
func (h *OAuthHandler) BeginQQ(w http.ResponseWriter, r *http.Request) {
	provider, _ := h.provider("qq")
	h.begin(w, r, provider)
}

// BeginLink starts an OAuth authorize flow whose callback will BIND the
// provider identity to the authenticated user (settings page "绑定" entry)
// instead of logging in. Requires JWT; returns the provider authorize URL as
// JSON so the frontend can navigate with the token already attached.
func (h *OAuthHandler) BeginLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	providerName := r.PathValue("provider")
	provider, _ := h.provider(providerName)
	if provider == nil || h.states == nil || h.linkIntents == nil {
		http.Error(w, "oauth unavailable", http.StatusNotFound)
		return
	}
	authorization, err := provider.Begin(h.states)
	if err != nil {
		http.Error(w, "oauth unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := h.linkIntents.SaveLink(authorization.State, userID); err != nil {
		http.Error(w, "oauth unavailable", http.StatusServiceUnavailable)
		return
	}
	h.setStateCookie(w, r, authorization.State)
	writeOAuthJSON(w, http.StatusOK, map[string]string{"url": authorization.URL})
}
func (h *OAuthHandler) begin(w http.ResponseWriter, r *http.Request, provider Provider) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if provider == nil || h.states == nil {
		http.Error(w, "oauth unavailable", http.StatusNotFound)
		return
	}
	authorization, err := provider.Begin(h.states)
	if err != nil {
		http.Error(w, "oauth unavailable", http.StatusServiceUnavailable)
		return
	}
	h.setStateCookie(w, r, authorization.State)
	http.Redirect(w, r, authorization.URL, http.StatusFound)
}
func (h *OAuthHandler) CallbackGitHub(w http.ResponseWriter, r *http.Request) {
	_, callback := h.provider("github")
	h.callback(w, r, callback)
}
func (h *OAuthHandler) CallbackGoogle(w http.ResponseWriter, r *http.Request) {
	_, callback := h.provider("google")
	h.callback(w, r, callback)
}
func (h *OAuthHandler) CallbackWeChat(w http.ResponseWriter, r *http.Request) {
	_, callback := h.provider("wechat")
	h.callback(w, r, callback)
}
func (h *OAuthHandler) CallbackQQ(w http.ResponseWriter, r *http.Request) {
	_, callback := h.provider("qq")
	h.callback(w, r, callback)
}
func (h *OAuthHandler) callback(w http.ResponseWriter, r *http.Request, provider CallbackProvider) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if provider == nil || h.states == nil || h.links == nil || h.auth == nil {
		http.Error(w, "oauth unavailable", http.StatusNotFound)
		return
	}
	state := r.URL.Query().Get("state")
	if !h.verifyStateCookie(w, r, state) {
		http.Error(w, "oauth callback failed", http.StatusUnauthorized)
		return
	}
	identity, err := provider.ProviderCallback(r.Context(), h.states, state, r.URL.Query().Get("code"))
	if err != nil {
		http.Error(w, "oauth callback failed", http.StatusUnauthorized)
		return
	}

	// 绑定流程（设置页「绑定第三方登录」发起的授权）：把身份绑定到发起绑定
	// 的用户并跳回设置页，而不是登录。
	if h.linkIntents != nil {
		if linkUserID, ok := h.linkIntents.ConsumeLink(state); ok {
			h.completeLink(w, r, linkUserID, identity)
			return
		}
	}

	// 邮箱缺失（微信/QQ）或提供方未断言已验证（A1 修复）时，都不直接按邮箱
	// 匹配/注册账号：先暂存身份并跳转前端完成注册页，由邮箱验证码确认归属。
	if strings.TrimSpace(identity.Email) == "" || !identity.EmailVerified {
		h.completePendingIdentity(w, r, identity)
		return
	}

	confirm := r.URL.Query().Get("confirm_link") == "true"
	result, linkErr := LinkExternalIdentity(h.links, identity, confirm)
	if linkErr != nil {
		if errors.Is(linkErr, ErrEmailConflict) && result.RequiresConfirmation {
			http.Error(w, "account binding confirmation required", http.StatusConflict)
			return
		}
		if errors.Is(linkErr, ErrEmailConflict) && !result.RequiresConfirmation {
			// 全新邮箱：首次 OAuth 登录即自动注册账号（无密码），并绑定身份。
			// 注册来源 IP 取自本次回调请求（与签发会话用的是同一份解析结果）。
			user, regErr := h.auth.RegisterExternal(identity.Email, identity.Name, h.clientIP(r))
			if regErr != nil {
				http.Error(w, "oauth registration failed", http.StatusBadRequest)
				return
			}
			if err := h.links.CreateIdentity(user.ID, identity); err != nil {
				http.Error(w, "oauth registration failed", http.StatusBadRequest)
				return
			}
			if h.OnUserRegistered != nil {
				_ = h.OnUserRegistered(r.Context(), user.ID)
			}
			result = LinkResult{UserID: user.ID, Created: true}
		} else {
			http.Error(w, "account binding failed", http.StatusBadRequest)
			return
		}
	}
	h.finishLogin(w, r, result.UserID, false)
}

// completePendingIdentity 处理无邮箱身份（微信/QQ）：已绑定则直接登录，
// 否则暂存身份并引导用户到前端完成注册页补充邮箱。
func (h *OAuthHandler) completePendingIdentity(w http.ResponseWriter, r *http.Request, identity ExternalIdentity) {
	if userID, err := h.links.FindIdentity(identity.Provider, identity.ProviderID); err == nil {
		h.finishLogin(w, r, userID, false)
		return
	}
	if h.pending == nil {
		http.Error(w, "oauth registration unavailable", http.StatusServiceUnavailable)
		return
	}
	token, err := randomString(32)
	if err != nil {
		http.Error(w, "oauth registration failed", http.StatusInternalServerError)
		return
	}
	if err := h.pending.SavePending(token, identity); err != nil {
		http.Error(w, "oauth registration failed", http.StatusInternalServerError)
		return
	}
	if h.FrontendBaseURL == "" {
		writeOAuthJSON(w, http.StatusAccepted, map[string]interface{}{"registration_required": true, "pending_token": token, "provider": identity.Provider, "name": identity.Name})
		return
	}
	redirect := strings.TrimRight(h.FrontendBaseURL, "/") + "/auth/complete"
	q := url.Values{}
	q.Set("token", token)
	q.Set("provider", identity.Provider)
	http.Redirect(w, r, redirect+"?"+q.Encode(), http.StatusFound)
}

// CompleteRegistration 完成无邮箱第三方身份的注册：校验邮箱验证码后，
// 为新邮箱创建账号或绑定到已注册账号（邮箱归属已由验证码证明）。
func (h *OAuthHandler) CompleteRegistration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOAuthJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if h.pending == nil || h.emailCodes == nil || h.auth == nil || h.links == nil {
		writeOAuthJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "oauth registration unavailable"})
		return
	}
	var input struct {
		Token string `json:"token"`
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || strings.TrimSpace(input.Token) == "" || strings.TrimSpace(input.Email) == "" || strings.TrimSpace(input.Code) == "" {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "token、邮箱与验证码均为必填"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	verified, err := h.emailCodes.VerifyCode(r.Context(), email, service.PurposeLogin, strings.TrimSpace(input.Code))
	if err != nil || !verified {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的验证码或验证码已过期"})
		return
	}
	identity, err := h.pending.ConsumePending(strings.TrimSpace(input.Token))
	if err != nil {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "授权会话已过期，请重新登录"})
		return
	}
	identity.Email = email
	var userID uuid.UUID
	if existing, err := h.links.FindUserByEmail(email); err == nil {
		userID = existing
	} else {
		user, regErr := h.auth.RegisterExternal(email, identity.Name, h.clientIP(r))
		if regErr != nil {
			writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "账号创建失败"})
			return
		}
		userID = user.ID
		if h.OnUserRegistered != nil {
			_ = h.OnUserRegistered(r.Context(), user.ID)
		}
	}
	if err := h.links.CreateIdentity(userID, identity); err != nil {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "绑定失败，请稍后重试"})
		return
	}
	h.finishLogin(w, r, userID, true)
}

// finishLogin 签发会话并交付令牌：asJSON 或未配置前端地址时返回 JSON，
// 否则以整页重定向把一次性令牌带到前端 /auth/callback。
func (h *OAuthHandler) finishLogin(w http.ResponseWriter, r *http.Request, userID uuid.UUID, asJSON bool) {
	user, pair, err := h.auth.LoginExternal(userID, h.sessionMetadata(r))
	if errors.Is(err, auth.ErrMFARequired) && h.challenges != nil {
		challenge, challengeErr := NewMFAChallenge()
		if challengeErr != nil {
			writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "oauth login failed"})
			return
		}
		if challengeErr = h.challenges.SaveChallenge(challenge, userID, 5*time.Minute); challengeErr != nil {
			writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "oauth login failed"})
			return
		}
		if asJSON || h.FrontendBaseURL == "" {
			writeOAuthJSON(w, http.StatusAccepted, map[string]interface{}{"mfa_required": true, "challenge": challenge, "user_id": userID})
			return
		}
		// OAuth 回调是浏览器整页导航，MFA 需要把用户带到前端 2FA 页输入验证码，
		// 直接返回 JSON 会导致浏览器停留在原始响应。
		redirect := strings.TrimRight(h.FrontendBaseURL, "/") + "/login/2fa"
		q := url.Values{}
		q.Set("challenge", challenge)
		http.Redirect(w, r, redirect+"?"+q.Encode(), http.StatusFound)
		return
	}
	if err != nil {
		if asJSON {
			writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "oauth login failed"})
			return
		}
		http.Error(w, "oauth login failed", http.StatusUnauthorized)
		return
	}
	if asJSON || h.FrontendBaseURL == "" {
		// API 专用场景或前端 fetch 调用：长期凭据同样只进 Cookie，响应体只给短期令牌。
		if err := h.auth.IssueCookies(w, r, pair); err != nil {
			writeOAuthJSON(w, http.StatusInternalServerError, map[string]string{"error": "oauth login failed"})
			return
		}
		writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"user_id": user.ID, "tokens": pair.WithoutRefresh()})
		return
	}
	// 浏览器整页导航：不在 URL 中直接携带令牌，改为签发一次性 ticket，
	// 由前端 /auth/callback 页面调用 /auth/oauth/exchange 换取令牌。
	if h.tickets == nil {
		http.Error(w, "oauth login unavailable", http.StatusServiceUnavailable)
		return
	}
	ticket, ticketErr := randomString(32)
	if ticketErr != nil {
		http.Error(w, "oauth login failed", http.StatusUnauthorized)
		return
	}
	if ticketErr = h.tickets.SaveTicket(ticket, LoginTicket{UserID: user.ID}); ticketErr != nil {
		http.Error(w, "oauth login failed", http.StatusUnauthorized)
		return
	}
	redirect := strings.TrimRight(h.FrontendBaseURL, "/") + "/auth/callback"
	q := url.Values{}
	q.Set("ticket", ticket)
	http.Redirect(w, r, redirect+"?"+q.Encode(), http.StatusFound)
}

// Exchange 用一次性 ticket 换取令牌：OAuth 回调以整页重定向把 ticket 带到前端
// /auth/callback，前端随后调用本接口换取真正的令牌，避免令牌出现在 URL 中。
func (h *OAuthHandler) Exchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || h.tickets == nil {
		writeOAuthJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var input struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	ticket, err := h.tickets.ConsumeTicket(strings.TrimSpace(input.Ticket))
	if err != nil {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired ticket"})
		return
	}
	user, err := h.auth.FindUserByID(ticket.UserID)
	if err != nil {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired ticket"})
		return
	}
	pair, err := h.auth.IssueSession(user, h.sessionMetadata(r))
	if err != nil {
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "oauth login failed"})
		return
	}
	if err := h.auth.IssueCookies(w, r, pair); err != nil {
		writeOAuthJSON(w, http.StatusInternalServerError, map[string]string{"error": "oauth login failed"})
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"user_id": user.ID, "tokens": pair.WithoutRefresh()})
}

// completeLink binds an OAuth identity to the user who initiated the binding
// flow and redirects the browser back to the settings page with the result.
func (h *OAuthHandler) completeLink(w http.ResponseWriter, r *http.Request, userID uuid.UUID, identity ExternalIdentity) {
	base := strings.TrimRight(h.FrontendBaseURL, "/")
	back := base + "/settings/security"
	if back == "/settings/security" {
		// 未配置前端地址时直接返回 JSON（API 专用场景）
		writeOAuthJSON(w, http.StatusOK, map[string]interface{}{"provider": identity.Provider, "email": identity.Email, "bound": true})
		return
	}
	if linkedUserID, err := h.links.FindIdentity(identity.Provider, identity.ProviderID); err == nil {
		if linkedUserID == userID {
			http.Redirect(w, r, back+"?oauth_bound="+identity.Provider, http.StatusFound)
			return
		}
		http.Redirect(w, r, back+"?oauth_error="+url.QueryEscape("该第三方账号已绑定其他用户"), http.StatusFound)
		return
	}
	if otherUserID, err := h.links.FindUserByEmail(strings.ToLower(strings.TrimSpace(identity.Email))); err == nil && otherUserID != userID {
		http.Redirect(w, r, back+"?oauth_error="+url.QueryEscape("该邮箱已绑定其他账号，请先在对应账号解绑"), http.StatusFound)
		return
	}
	if err := h.links.CreateIdentity(userID, identity); err != nil {
		http.Redirect(w, r, back+"?oauth_error="+url.QueryEscape("绑定失败，请稍后重试"), http.StatusFound)
		return
	}
	http.Redirect(w, r, back+"?oauth_bound="+identity.Provider, http.StatusFound)
}

func writeOAuthJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

var _ = uuid.Nil
