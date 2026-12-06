package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Cookie 名。带 `__Host-` 前缀的版本在可信传输下使用：前缀要求 Secure + 不设 Domain +
// Path=/，浏览器会拒绝任何非 host-only、非安全连接的写入，也就堵死了兄弟子域投放同名
// Cookie 这一类攻击（详见 docs/rpicx-spec-12-auth-hardening.md §1.1）。
// 明文 http 的开发环境用不带前缀的同名变体，否则浏览器直接拒收、登录不可用。
const (
	RefreshCookieName        = "__Host-rpicx_rt"
	RefreshCookieNamePlain   = "rpicx_rt"
	CSRFCookieName           = "__Host-rpicx_csrf"
	CSRFCookieNamePlain      = "rpicx_csrf"
	refreshCookiePath        = "/"
	CSRFHeaderName           = "X-CSRF-Token"
	RequestedWithHeaderName  = "X-Requested-With"
	RequestedWithHeaderValue = "rpicx"
)

// ErrInsecureAuthRequest 表示生产环境收到了非可信传输的请求。宁可不发凭据，
// 也不下发一个浏览器会当成明文长期凭据处理的 Cookie（fail-closed）。
var ErrInsecureAuthRequest = errors.New("auth cookies require a secure transport")

// CookiePolicy 是一次请求实际采用的 Cookie 属性。
type CookiePolicy struct {
	Secure        bool
	HostPrefix    bool
	SameSite      http.SameSite
	RefreshMaxAge time.Duration
}

// cookiePolicy 依据请求的传输可信度与配置决定 Cookie 属性。
func (s *Service) cookiePolicy(r *http.Request) (CookiePolicy, error) {
	secure := requestIsSecure(r) || s.cfg.ForceSecureCookies
	if !secure && s.cfg.RequireSecureCookies {
		return CookiePolicy{}, ErrInsecureAuthRequest
	}
	if !secure {
		log.Printf("auth cookie degraded to non-secure transport for host %q (dev only; production must sit behind TLS)", r.Host)
	}
	policy := CookiePolicy{Secure: secure, HostPrefix: secure, RefreshMaxAge: s.cfg.RefreshTTL}
	switch strings.ToLower(s.cfg.CookieSameSite) {
	case "lax":
		policy.SameSite = http.SameSiteLaxMode
	case "none":
		// 跨可注册域部署时浏览器只接受 None + Secure；CSRF 防护因此成为强制项。
		policy.SameSite = http.SameSiteNoneMode
		policy.Secure = true
		policy.HostPrefix = true
	default:
		policy.SameSite = http.SameSiteStrictMode
	}
	return policy, nil
}

// RequestIsSecure 供其他包（如 OAuth state Cookie）复用同一传输可信度判定。
func RequestIsSecure(r *http.Request) bool { return requestIsSecure(r) }

// requestIsSecure 判定请求是否走在可信传输上：直接 TLS，或经反向代理透传的
// X-Forwarded-Proto=https。代理层（deploy/openresty/gateway.conf）负责把 80 端口 301 到 https，
// 并设置该头。
func requestIsSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(firstForwardedValue(r.Header.Get("X-Forwarded-Proto"))), "https")
}

func firstForwardedValue(raw string) string {
	if before, _, ok := strings.Cut(raw, ","); ok {
		return before
	}
	return raw
}

func (s *Service) refreshCookieName(policy CookiePolicy) string {
	if policy.HostPrefix {
		return RefreshCookieName
	}
	return RefreshCookieNamePlain
}

func (s *Service) csrfCookieName(policy CookiePolicy) string {
	if policy.HostPrefix {
		return CSRFCookieName
	}
	return CSRFCookieNamePlain
}

// IssueCookies 把轮换出来的 refresh token 与 CSRF 双重提交值写进响应 Cookie。
// refresh 只走 HttpOnly：响应体里不再有它，前端的 JS 也就读不到（S-30）。
func (s *Service) IssueCookies(w http.ResponseWriter, r *http.Request, pair TokenPair) error {
	policy, err := s.cookiePolicy(r)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.refreshCookieName(policy),
		Value:    pair.RefreshToken,
		Path:     refreshCookiePath,
		MaxAge:   int(policy.RefreshMaxAge.Seconds()),
		Secure:   policy.Secure,
		HttpOnly: true,
		SameSite: policy.SameSite,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     s.csrfCookieName(policy),
		Value:    pair.CSRFToken,
		Path:     refreshCookiePath,
		MaxAge:   int(policy.RefreshMaxAge.Seconds()),
		Secure:   policy.Secure,
		HttpOnly: false, // 双重提交：前端要把它原样放进 X-CSRF-Token 头。
		SameSite: policy.SameSite,
	})
	return nil
}

// ClearCookies 清掉两条 Cookie。带前缀与不带前缀的变体都发一次空值，
// 覆盖「部署期间降级过」或「回滚后再上线」留下的另一份。
func (s *Service) ClearCookies(w http.ResponseWriter, r *http.Request) error {
	policy, err := s.cookiePolicy(r)
	if err != nil {
		return err
	}
	for _, name := range []string{RefreshCookieName, RefreshCookieNamePlain} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: refreshCookiePath, MaxAge: -1, Secure: policy.Secure, HttpOnly: true, SameSite: policy.SameSite})
	}
	for _, name := range []string{CSRFCookieName, CSRFCookieNamePlain} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: refreshCookiePath, MaxAge: -1, Secure: policy.Secure, HttpOnly: false, SameSite: policy.SameSite})
	}
	return nil
}

// RefreshTokenFromRequest 取承载在 Cookie 里的 refresh token。
func (s *Service) RefreshTokenFromRequest(r *http.Request) (string, bool) {
	for _, name := range []string{RefreshCookieName, RefreshCookieNamePlain} {
		if cookie, err := r.Cookie(name); err == nil && strings.TrimSpace(cookie.Value) != "" {
			return cookie.Value, true
		}
	}
	return "", false
}

// CSRFToken 生成与某条会话链绑定的双重提交值：hex(sessionID) + "." + HMAC(secret, sessionID)。
// 无状态可校验，不需要额外存列；攻击者读不到站内 Cookie，也就造不出匹配的 header。
func (s *Service) CSRFToken(sessionID uuid.UUID) string {
	return sessionID.String() + "." + s.csrfMAC(sessionID)
}

func (s *Service) csrfMAC(sessionID uuid.UUID) string {
	mac := hmac.New(sha256.New, s.csrfSecret())
	mac.Write([]byte(sessionID.String()))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyCSRFToken 校验 header 里的值与它自带的会话 ID 是否配得上。
// 只证明「这个请求带着与 Cookie 同源的凭据」，会话是否仍有效由令牌链自己判定。
func (s *Service) VerifyCSRFToken(value string) bool {
	_, ok := s.parseCSRFToken(value)
	return ok
}

// VerifyCSRFTokenForRequest 在 VerifyCSRFToken 之上把令牌绑定的会话 ID 与
// 本次请求 refresh Cookie 所属会话链做一致性比对：即使攻击者能写入/拿到
// 某个合法 CSRF 值，它也必须与当前浏览器 Cookie 的会话同链才通过（审查 L3）。
func (s *Service) VerifyCSRFTokenForRequest(r *http.Request, value string) bool {
	sessionID, ok := s.parseCSRFToken(value)
	if !ok {
		return false
	}
	_, cookieSessionID, cookieOK := s.SessionFromRefreshCookie(r)
	if !cookieOK || cookieSessionID != sessionID {
		return false
	}
	return true
}

func (s *Service) parseCSRFToken(value string) (uuid.UUID, bool) {
	sessionPart, macPart, ok := strings.Cut(strings.TrimSpace(value), ".")
	if !ok || sessionPart == "" || macPart == "" {
		return uuid.Nil, false
	}
	sessionID, err := uuid.Parse(sessionPart)
	if err != nil {
		return uuid.Nil, false
	}
	if subtle.ConstantTimeCompare([]byte(macPart), []byte(s.csrfMAC(sessionID))) != 1 {
		return uuid.Nil, false
	}
	return sessionID, true
}

// CSRFHeaderFromRequest 取请求头里的双重提交值。
func CSRFHeaderFromRequest(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get(CSRFHeaderName))
}

func (s *Service) csrfSecret() []byte {
	if len(s.cfg.CSRFSecret) >= 32 {
		return s.cfg.CSRFSecret
	}
	// 没配独立密钥时退回签名私钥模数派生的值：同一部署内多实例稳定一致，
	// 且不对外可读（公钥可以公开，私钥模数不行）。
	sum := sha256.Sum256(append(s.cfg.PrivateKey.N.Bytes(), []byte("rpicx-spec12-csrf")...))
	return sum[:]
}
