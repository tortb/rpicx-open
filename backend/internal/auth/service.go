package auth

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/security"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailExists        = errors.New("email already exists")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
	ErrMFARequired        = errors.New("MFA verification required")
	ErrInvalidMFA         = errors.New("invalid MFA verification")
	ErrBanned             = errors.New("account is banned")

	errNilDB            = errors.New("db is required")
	errInvalidSeedEmail = errors.New("invalid admin seed email")
)

type UserStore interface {
	CreateUser(user *model.User) error
	FindUserByEmail(email string) (*model.User, error)
	FindUserByID(id uuid.UUID) (*model.User, error)
	ResetPassword(userID uuid.UUID, passwordHash string) error
	ChainStore
}

type Config struct {
	PrivateKey   *rsa.PrivateKey
	PublicKey    *rsa.PublicKey
	Secret       []byte
	Issuer       string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	Argon2       *security.Argon2Params
	MFAEncrypter *security.Encrypter
	// RefreshGrace 是并发刷新的容错窗口（Spec 12 §3.3）：同一旧令牌在窗口内的重复
	// 使用视为多标签页竞争并放行，超窗口才判定为重放盗用。
	RefreshGrace time.Duration
	// CookieSameSite 取 "strict"（默认）| "lax" | "none"。跨可注册域部署只能用 none，
	// 此时 CSRF 双重提交是唯一的跨站屏障。
	CookieSameSite string
	// ForceSecureCookies 在无 TLS、无 X-Forwarded-Proto 的情况下仍下发 Secure/__Host- Cookie
	// （前置 TLS 代理不可信时的兜底）。
	ForceSecureCookies bool
	// RequireSecureCookies 为生产 fail-closed：非可信传输直接拒绝下发凭据。
	RequireSecureCookies bool
	// CSRFSecret 是双重提交令牌的 HMAC 密钥；留空则从签名私钥派生（同部署内多实例一致）。
	CSRFSecret []byte
	// OnRefreshReuse 在判定盗用、整条链已吊销之后回调，供上层写审计与发告警。
	OnRefreshReuse func(UserID, FamilyID uuid.UUID)
}

type Service struct {
	store UserStore
	cfg   Config
	// dummyOnce/dummyHash 支撑「账号不存在」分支的等成本校验（安全审计 S-45①）：
	// 原本这条分支只查库就返回，响应比「密码错误」快一个数量级，
	// 登录接口因此成了邮箱枚举器 —— 注册路径已刻意做成对称耗时，登录却没有。
	dummyOnce sync.Once
	dummyHash string
	// totpReplay 抑制同一 TOTP 验证码在窗口内被重复使用；nil 表示未启用。
	totpReplay TOTPReplayGuard
}

// equalizeCredentialCheck 用一把按当前参数现算的假哈希跑一次真实 Argon2id 校验，
// 使「账号不存在」与「密码错误」两条分支的耗时一致。哈希只算一次并复用（sync.Once）。
func (s *Service) equalizeCredentialCheck(password string) {
	s.dummyOnce.Do(func() {
		hash, err := s.hashPassword("rpicx-spec09-timing-equalizer")
		if err == nil {
			s.dummyHash = hash
		}
	})
	if s.dummyHash == "" {
		return
	}
	_, _ = security.VerifyPassword(s.dummyHash, password)
}

type SessionMetadata struct{ DeviceName, UserAgent, IPAddress string }

// TokenPair 是签发结果。RefreshToken 只在平滑迁移端点与单测里可读；
// 生产登录/刷新响应通过 HttpOnly Cookie 下发（Spec 12 §1.1），不进 JSON body。
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	SessionID    string `json:"session_id"`
	CSRFToken    string `json:"csrf_token"`
}

func NewService(store UserStore, cfg Config) (*Service, error) {
	if store == nil {
		return nil, errors.New("user store is required")
	}
	if cfg.PrivateKey == nil || cfg.PublicKey == nil {
		if len(cfg.Secret) < 32 {
			return nil, errors.New("RS256 keys are required")
		}
		return nil, errors.New("RS256 keys are required; HS256 secret is no longer accepted")
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "rpicx-open"
	}
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = 15 * time.Minute
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = 30 * 24 * time.Hour
	}
	return &Service{store: store, cfg: cfg}, nil
}

// hashPassword hashes with Argon2id using the configured parameters, or the
// OWASP baseline defaults when none are set.
func (s *Service) hashPassword(password string) (string, error) {
	if s.cfg.Argon2 != nil {
		return security.HashPasswordWith(password, *s.cfg.Argon2)
	}
	return security.HashPassword(password)
}

func (s *Service) RegisterWithMetadata(email, password, nickname string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || security.ValidatePassword(password) != nil {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	if _, err := s.store.FindUserByEmail(email); err == nil {
		return nil, TokenPair{}, ErrEmailExists
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, TokenPair{}, err
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return nil, TokenPair{}, err
	}
	// PostgreSQL inet 列不接受空字符串：IP 缺失时统一落 security.UnknownIP（0.0.0.0）。
	// 真实来源由调用方经 security.ClientIP 逐跳剥离得到，这里只做入库前的清洗。
	ip := security.NormalizeIPForStore(metadata.IPAddress)
	user := &model.User{ID: uuid.New(), Email: email, PasswordHash: string(hash), Nickname: strings.TrimSpace(nickname), Role: "user", RegisterIP: ip, LastLoginIP: ip}
	if err := s.store.CreateUser(user); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, TokenPair{}, ErrEmailExists
		}
		return nil, TokenPair{}, err
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

func (s *Service) RegisterPhone(phone, password, nickname string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" || security.ValidatePassword(password) != nil {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return nil, TokenPair{}, err
	}
	ip := security.NormalizeIPForStore(metadata.IPAddress)
	verified := true
	user := &model.User{ID: uuid.New(), PasswordHash: string(hash), Nickname: strings.TrimSpace(nickname), Role: "user", Phone: &phone, PhoneVerified: verified, RegisterIP: ip, LastLoginIP: ip}
	if err := s.store.CreateUser(user); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, TokenPair{}, ErrInvalidCredentials
		}
		return nil, TokenPair{}, err
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

// RegisterAccount creates a new email/password account **without** issuing any
// tokens. It is used by the public registration endpoint so that the response
// is identical whether or not the email is already registered, which removes
// the account-enumeration oracle. Callers must treat ErrEmailExists the same as
// success and tell the user to sign in.
//
// The password is hashed *before* the email lookup on purpose: Argon2id is
// deliberately slow, so doing it first keeps the timing of the "email exists"
// and "email is new" paths close enough to avoid a timing side channel.
func (s *Service) RegisterAccount(email, password, nickname string, metadata SessionMetadata) (*model.User, error) {
	email = normalizeEmail(email)
	if !validEmail(email) || security.ValidatePassword(password) != nil {
		return nil, ErrInvalidCredentials
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.FindUserByEmail(email); err == nil {
		return nil, ErrEmailExists
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	// PostgreSQL inet 列不接受空字符串：IP 缺失时统一落 security.UnknownIP（0.0.0.0）。
	ip := security.NormalizeIPForStore(metadata.IPAddress)
	user := &model.User{ID: uuid.New(), Email: email, PasswordHash: string(hash), Nickname: strings.TrimSpace(nickname), Role: "user", RegisterIP: ip, LastLoginIP: ip}
	if err := s.store.CreateUser(user); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrEmailExists
		}
		return nil, err
	}
	return user, nil
}

// ResetPassword validates the new password, hashes it and invalidates all of
// the user's existing sessions/refresh tokens so every other device is logged
// out after a successful reset.
func (s *Service) ResetPassword(userID uuid.UUID, password string) error {
	if err := security.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return err
	}
	return s.store.ResetPassword(userID, hash)
}

// ChangePassword verifies the current password, then applies the new one
// (same session-invalidation semantics as ResetPassword).
func (s *Service) ChangePassword(userID uuid.UUID, currentPassword, newPassword string) error {
	user, err := s.store.FindUserByID(userID)
	if err != nil {
		return ErrInvalidCredentials
	}
	if ok, verifyErr := security.VerifyPassword(user.PasswordHash, currentPassword); verifyErr != nil || !ok {
		return ErrInvalidCredentials
	}
	return s.ResetPassword(userID, newPassword)
}

// FindUserByID 暴露按 ID 取用户，供 OAuth 换取等路径在拿到 ticket 后取回身份。
func (s *Service) FindUserByID(userID uuid.UUID) (*model.User, error) {
	return s.store.FindUserByID(userID)
}

// FindUserByEmail returns a user by their (normalized) email address.
func (s *Service) FindUserByEmail(email string) (*model.User, error) {
	return s.store.FindUserByEmail(normalizeEmail(email))
}

func (s *Service) FindUserByPhone(phone string) (*model.User, error) {
	store, ok := s.store.(interface {
		FindUserByPhone(string) (*model.User, error)
	})
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return store.FindUserByPhone(strings.TrimSpace(phone))
}

func (s *Service) BindPhone(userID uuid.UUID, phone string) error {
	store, ok := s.store.(interface{ BindPhone(uuid.UUID, string) error })
	if !ok {
		return errors.New("phone binding is unavailable")
	}
	return store.BindPhone(userID, strings.TrimSpace(phone))
}

// RegisterExternal creates a user account without a password, used when a
// first-time OAuth login is accepted. The caller is responsible for binding
// the external identity afterwards.
//
// ip 必须是调用方从**当前请求**里解析出的客户端 IP（security.ClientIP + 逐跳剥离），
// 不能再写死 0.0.0.0：注册来源 IP 是风控与限速的唯一抓手，写死等于放弃对批量
// 第三方注册的溯源。为空/非法时由 NormalizeIPForStore 回退 UnknownIP（inet 不接受空串）。
func (s *Service) RegisterExternal(email, nickname, ip string) (*model.User, error) {
	email = normalizeEmail(email)
	if !validEmail(email) {
		return nil, ErrInvalidCredentials
	}
	ip = security.NormalizeIPForStore(ip)
	user := &model.User{ID: uuid.New(), Email: email, Nickname: strings.TrimSpace(nickname), Role: "user", RegisterIP: ip, LastLoginIP: ip}
	if err := s.store.CreateUser(user); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrEmailExists
		}
		return nil, err
	}
	return user, nil
}

func (s *Service) Login(email, password string) (*model.User, TokenPair, error) {
	return s.LoginWithMetadata(email, password, SessionMetadata{})
}

// passwordHashUpdater 由「支持单独更新密码哈希、不影响会话」的存储实现。
type passwordHashUpdater interface {
	UpdatePasswordHash(userID uuid.UUID, passwordHash string) error
}

// upgradeLegacyPasswordHash 把校验通过的旧 bcrypt 哈希就地升级为 Argon2id，
// 否则老账号会一直停留在弱哈希上直到用户主动改密（安全审查问题 19）。
// 属尽力而为：失败仅跳过升级，不影响本次登录（下次登录会重试）。
func (s *Service) upgradeLegacyPasswordHash(user *model.User, password string) {
	if !strings.HasPrefix(user.PasswordHash, "$2") {
		return
	}
	updater, ok := s.store.(passwordHashUpdater)
	if !ok {
		return
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return
	}
	if err := updater.UpdatePasswordHash(user.ID, hash); err == nil {
		user.PasswordHash = hash
	}
}

func (s *Service) LoginWithMetadata(email, password string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	user, err := s.store.FindUserByEmail(normalizeEmail(email))
	if err != nil {
		// 账号不存在也要付出一样的 Argon2id 代价，否则响应时间本身就是「该邮箱已注册」的预言机。
		s.equalizeCredentialCheck(password)
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	// 封禁判定放在密码校验之后：封禁状态只对「凭据正确的人」可见，
	// 否则用任意错误密码即可枚举某个邮箱是否被封禁（审查 L6）。
	if ok, verifyErr := security.VerifyPassword(user.PasswordHash, password); verifyErr != nil || !ok {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	if user.BannedAt != nil {
		return nil, TokenPair{}, ErrBanned
	}
	// 旧 bcrypt 哈希校验通过后就地升级为 Argon2id（安全审查问题 19）。
	s.upgradeLegacyPasswordHash(user, password)
	if mfaStore, ok := s.store.(MFAStore); ok {
		if factor, factorErr := mfaStore.FindMFA(user.ID); factorErr == nil && factor.Enabled {
			return user, TokenPair{}, ErrMFARequired
		}
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

// LoginWithEmail authenticates a user by email only (used for email verification code login).
// If user not found, returns ErrInvalidCredentials so caller can auto-register.
func (s *Service) LoginWithEmail(email, ip, ua string) (*model.User, TokenPair, error) {
	user, err := s.store.FindUserByEmail(normalizeEmail(email))
	if err != nil {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	if user.BannedAt != nil {
		return nil, TokenPair{}, ErrBanned
	}
	return s.LoginExternal(user.ID, SessionMetadata{IPAddress: ip, UserAgent: ua})
}

func (s *Service) LoginExternal(userID uuid.UUID, metadata SessionMetadata) (*model.User, TokenPair, error) {
	user, err := s.store.FindUserByID(userID)
	if err != nil {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	if user.BannedAt != nil {
		return nil, TokenPair{}, ErrBanned
	}
	if mfaStore, ok := s.store.(MFAStore); ok {
		if factor, factorErr := mfaStore.FindMFA(userID); factorErr == nil && factor.Enabled {
			return user, TokenPair{}, ErrMFARequired
		}
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

func (s *Service) VerifyMFAAndIssue(userID uuid.UUID, code string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	user, err := s.store.FindUserByID(userID)
	if err != nil {
		return nil, TokenPair{}, ErrInvalidCredentials
	}
	if user.BannedAt != nil {
		return nil, TokenPair{}, ErrBanned
	}
	factorStore, ok := s.store.(MFAStore)
	if !ok {
		return nil, TokenPair{}, ErrInvalidMFA
	}
	factor, err := factorStore.FindMFA(userID)
	if err != nil || !factor.Enabled {
		return nil, TokenPair{}, ErrInvalidMFA
	}
	secret := factor.TOTPSecret
	if s.cfg.MFAEncrypter != nil {
		secret, err = s.cfg.MFAEncrypter.DecryptString(factor.TOTPSecret, "mfa:"+userID.String())
		if err != nil {
			return nil, TokenPair{}, ErrInvalidMFA
		}
	}
	valid := false
	step, totpOK := security.VerifyTOTPStep(secret, code, time.Now())
	valid = totpOK
	if totpOK && s.totpReplay != nil && !s.totpReplay.Claim(userID, step) {
		// 验证码本身正确但已被使用过：直接拒绝，且不再尝试恢复码。
		return nil, TokenPair{}, ErrInvalidMFA
	}
	if !totpOK {
		err = factorStore.ConsumeRecoveryCode(userID, code)
		valid = err == nil
	}
	if !valid {
		return nil, TokenPair{}, ErrInvalidMFA
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

// Refresh 用旧 refresh token 换发新会话令牌：轮换 + 复用检测 + 并发容错窗口（Spec 12 §3）。
// 返回的 TokenPair.RefreshToken 只用于平滑迁移端点与单测断言，
// 生产路径由 handler 写进 HttpOnly Cookie，不进 JSON body。
func (s *Service) Refresh(raw string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodRS256 {
			return nil, ErrInvalidRefresh
		}
		return s.cfg.PublicKey, nil
	}, jwt.WithIssuer(s.cfg.Issuer), jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil || token == nil || !token.Valid {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	// access 与 refresh 共用同一把签名密钥：必须显式要求 type=refresh，
	// 否则 access token 可以被当作长期凭据送进刷新端点（审查信息项）。
	subject, _ := claims["sub"].(string)
	jti, _ := claims["jti"].(string)
	claimType, _ := claims["type"].(string)
	if subject == "" || jti == "" || claimType != "refresh" {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	claim, err := s.store.ClaimRefreshToken(hashToken(raw), time.Now(), s.refreshGrace())
	if err != nil {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	switch claim.Status {
	case ClaimReuseDetected:
		// 整条链已由存储层吊销；这里只负责上报，让上层写审计并发告警。
		if s.cfg.OnRefreshReuse != nil {
			s.cfg.OnRefreshReuse(claim.UserID, claim.FamilyID)
		}
		return nil, TokenPair{}, ErrRefreshReused
	case ClaimFresh, ClaimReplayInGrace:
	default:
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	if claim.UserID.String() != subject {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	user, err := s.store.FindUserByID(claim.UserID)
	if err != nil {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	if err := s.checkAccountUsable(user); err != nil {
		return nil, TokenPair{}, err
	}
	pair, err := s.rotateIntoChain(user, claim.FamilyID, metadata)
	return user, pair, err
}

// WithoutRefresh 返回一份不含长期凭据的副本：响应体只能给这个形态，
// 长期凭据走 HttpOnly Cookie（Spec 12 §1.1）。
func (p TokenPair) WithoutRefresh() TokenPair {
	p.RefreshToken = ""
	return p
}

// SetRefreshReuseHandler 在服务构造完成之后再挂盗用回调：
// 告警通道（通知服务 / 审计日志器）往往比认证服务晚装配。
func (s *Service) SetRefreshReuseHandler(handler func(userID, familyID uuid.UUID)) {
	s.cfg.OnRefreshReuse = handler
}

// SetTOTPReplayGuard 注入 TOTP 重放抑制器（未注入时行为与旧版一致）。
func (s *Service) SetTOTPReplayGuard(guard TOTPReplayGuard) { s.totpReplay = guard }

func (s *Service) refreshGrace() time.Duration {
	if s.cfg.RefreshGrace > 0 {
		return s.cfg.RefreshGrace
	}
	return 10 * time.Second
}

// parseRefreshToken 校验 refresh JWT 的签名与声明，取出用户与会话链。
// 只验签不消费令牌，用于登出与平滑迁移这两类「需要知道这是哪条链」的路径。
func (s *Service) parseRefreshToken(raw string) (userID, sessionID uuid.UUID, err error) {
	claims := &jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(strings.TrimSpace(raw), claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method != jwt.SigningMethodRS256 {
			return nil, ErrInvalidRefresh
		}
		return s.cfg.PublicKey, nil
	}, jwt.WithIssuer(s.cfg.Issuer), jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return uuid.Nil, uuid.Nil, ErrInvalidRefresh
	}
	if typ, _ := (*claims)["type"].(string); typ != "refresh" {
		return uuid.Nil, uuid.Nil, ErrInvalidRefresh
	}
	subject, _ := (*claims)["sub"].(string)
	userID, err = uuid.Parse(subject)
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrInvalidRefresh
	}
	// 上线前签发的旧令牌没有 sid 声明，此时链身份就是令牌自己的会话行。
	if sid, ok := (*claims)["sid"].(string); ok {
		if parsed, parseErr := uuid.Parse(sid); parseErr == nil {
			sessionID = parsed
		}
	}
	return userID, sessionID, nil
}

// SessionFromRefreshCookie 从请求里的 HttpOnly 令牌解析出「哪条会话链」，
// 让登出在没有 Access Token 的情况下也能服务端吊销（access 过期后仍能干净登出）。
func (s *Service) SessionFromRefreshCookie(r *http.Request) (userID, sessionID uuid.UUID, ok bool) {
	raw, found := s.RefreshTokenFromRequest(r)
	if !found {
		return uuid.Nil, uuid.Nil, false
	}
	userID, sessionID, err := s.parseRefreshToken(raw)
	if err != nil {
		return uuid.Nil, uuid.Nil, false
	}
	if sessionID == uuid.Nil {
		stored, lookupErr := s.store.FindRefreshToken(hashToken(strings.TrimSpace(raw)))
		if lookupErr != nil {
			return uuid.Nil, uuid.Nil, false
		}
		sessionID = familyIDOf(stored)
	}
	return userID, sessionID, true
}

// LegacyMigrate 是平滑迁移的一次性换取（Spec 12 §7）：把仍躺在 localStorage 里的
// 旧 refresh token 换成 Cookie 会话，并立即作废旧令牌。端点自身有截止时间，
// 过期后应连同本函数一起删除。
func (s *Service) LegacyMigrate(raw string, metadata SessionMetadata) (*model.User, TokenPair, error) {
	userID, _, err := s.parseRefreshToken(raw)
	if err != nil {
		return nil, TokenPair{}, err
	}
	hash := hashToken(strings.TrimSpace(raw))
	stored, err := s.store.FindRefreshToken(hash)
	if err != nil {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	if stored.Kind == model.RefreshKindResetLink || stored.RevokedAt != nil || !stored.ExpiresAt.After(time.Now()) {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	// 先作废再换发：换取成功的旧令牌不可能被第二次使用。
	if err := s.store.RevokeTokenByHash(hash, time.Now()); err != nil {
		return nil, TokenPair{}, err
	}
	user, err := s.store.FindUserByID(userID)
	if err != nil {
		return nil, TokenPair{}, ErrInvalidRefresh
	}
	if err := s.checkAccountUsable(user); err != nil {
		return nil, TokenPair{}, err
	}
	pair, err := s.IssueSession(user, metadata)
	return user, pair, err
}

// checkAccountUsable 是「能不能给它发令牌」的唯一判定点：封禁与注销流程中的账号
// 一律拒绝，所有登录方式与刷新都走这里，行为一致。
// 配额不在此拦截：登录只校验凭据与会话，容量判定留给上传闸门。
func (s *Service) checkAccountUsable(user *model.User) error {
	if user == nil {
		return ErrInvalidCredentials
	}
	if user.BannedAt != nil {
		return ErrBanned
	}
	if user.DeactivateStatus != "" && user.DeactivateStatus != "none" {
		return ErrBanned
	}
	return nil
}

// Logout 吊销给定会话链及其全部 refresh token，使旧凭据无法再换新 token。
// sessionID 为 uuid.Nil 时吊销该用户所有会话。
//
// 单会话吊销**不再**递增 token_version：否则在一台设备上登出会把其他设备的
// access token 一起打失效。该设备自己的 access token 由 sid 存活校验即时失效
// （middleware/jwt.go）。
func (s *Service) Logout(userID, sessionID uuid.UUID) error {
	revoker, ok := s.store.(interface {
		RevokeSession(userID, sessionID uuid.UUID, now time.Time) error
	})
	if !ok {
		return nil
	}
	if sessionID == uuid.Nil {
		return s.LogoutAll(userID)
	}
	return revoker.RevokeSession(userID, sessionID, time.Now())
}

// LogoutAll 吊销用户全部会话并递增 token_version，使已签发的 access token 立即失效。
func (s *Service) LogoutAll(userID uuid.UUID) error {
	all, ok := s.store.(interface {
		RevokeAllSessions(userID uuid.UUID, now time.Time) error
	})
	if !ok {
		return nil
	}
	return all.RevokeAllSessions(userID, time.Now())
}

// IssueSession 是全仓库唯一的令牌签发入口（Spec 12 §5.1）：任何登录方式在验证凭据后
// 都必须调用它，其他位置不得自行签发。封禁/注销校验也在这里统一执行。
func (s *Service) IssueSession(user *model.User, metadata SessionMetadata) (TokenPair, error) {
	if err := s.checkAccountUsable(user); err != nil {
		return TokenPair{}, err
	}
	now := time.Now()
	// 会话来源 IP 入库前统一清洗：sessions.ip_address 是 inet 列，空串会让整条插入失败；
	// 真实客户端 IP 由调用方经 security.ClientIP 逐跳剥离得到，这里不重复解析逻辑。
	metadata.IPAddress = security.NormalizeIPForStore(metadata.IPAddress)
	session := &model.Session{ID: uuid.New(), UserID: user.ID, DeviceName: metadata.DeviceName, UserAgent: metadata.UserAgent, IPAddress: metadata.IPAddress, LastSeenAt: now, ExpiresAt: now.Add(s.cfg.RefreshTTL)}
	return s.issueIntoChain(user, session, metadata, now)
}

// rotateIntoChain 是刷新路径的接续签发：链不变（同一台设备的同一条会话），
// 只换令牌并原地更新会话行 —— 轮换不得往设备列表里插新行。
func (s *Service) rotateIntoChain(user *model.User, familyID uuid.UUID, metadata SessionMetadata) (TokenPair, error) {
	now := time.Now()
	access, err := s.signToken(user, "access", uuid.New(), familyID, now, s.cfg.AccessTTL)
	if err != nil {
		return TokenPair{}, err
	}
	refreshRaw, err := s.signToken(user, "refresh", uuid.New(), familyID, now, s.cfg.RefreshTTL)
	if err != nil {
		return TokenPair{}, err
	}
	successor := &model.RefreshToken{ID: uuid.New(), UserID: user.ID, SessionID: &familyID, FamilyID: &familyID, TokenHash: hashToken(refreshRaw), Kind: model.RefreshKindSession, ExpiresAt: now.Add(s.cfg.RefreshTTL)}
	if err := s.store.CommitRotation(familyID, successor, now); err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: access, RefreshToken: refreshRaw, TokenType: "Bearer", ExpiresIn: int64(s.cfg.AccessTTL.Seconds()), SessionID: familyID.String(), CSRFToken: s.CSRFToken(familyID)}, nil
}

func (s *Service) issueIntoChain(user *model.User, session *model.Session, metadata SessionMetadata, now time.Time) (TokenPair, error) {
	access, err := s.signToken(user, "access", uuid.New(), session.ID, now, s.cfg.AccessTTL)
	if err != nil {
		return TokenPair{}, err
	}
	refreshRaw, err := s.signToken(user, "refresh", uuid.New(), session.ID, now, s.cfg.RefreshTTL)
	if err != nil {
		return TokenPair{}, err
	}
	token := &model.RefreshToken{ID: uuid.New(), UserID: user.ID, SessionID: &session.ID, FamilyID: &session.ID, TokenHash: hashToken(refreshRaw), Kind: model.RefreshKindSession, ExpiresAt: now.Add(s.cfg.RefreshTTL)}
	// 会话行的 refresh_token/current_token_hash 都带 UNIQUE 约束，插入时必须就带真实哈希：
	// 留空串会让第二条会话（任何用户的第二次登录）撞上空串之间的唯一冲突。
	// 轮换后由 CommitRotation 覆写为链上最新令牌。
	session.RefreshToken = token.TokenHash
	session.CurrentTokenHash = &token.TokenHash
	if err := s.store.BeginChain(session, token); err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: access, RefreshToken: refreshRaw, TokenType: "Bearer", ExpiresIn: int64(s.cfg.AccessTTL.Seconds()), SessionID: session.ID.String(), CSRFToken: s.CSRFToken(session.ID)}, nil
}

// signToken 是全仓库唯一的 JWT 签名点（由 spec12_arch_test.go 静态守卫）。
// kind 区分 access/refresh；sid 声明承载会话链 ID，使中间件能按会话粒度即时吊销；
// ver 为 Access Token 吊销版本号：中间件比对用户当前的 token_version，
// 使改密 / 全设备登出后旧 Access Token 立即失效（安全审查问题 7）。
func (s *Service) signToken(user *model.User, kind string, id, sessionID uuid.UUID, now time.Time, ttl time.Duration) (string, error) {
	claims := jwt.MapClaims{"sub": user.ID.String(), "jti": id.String(), "type": kind, "sid": sessionID.String(), "ver": user.TokenVersion, "iss": s.cfg.Issuer, "iat": now.Unix(), "exp": now.Add(ttl).Unix()}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(s.cfg.PrivateKey)
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
func validEmail(email string) bool {
	return strings.Contains(email, "@") && !strings.HasPrefix(email, "@") && !strings.HasSuffix(email, "@")
}
func ParseRS256Keys(privatePEM, publicPEM []byte) (*rsa.PrivateKey, *rsa.PublicKey, error) {
	privateKey, err := security.ParseRS256PrivateKey(privatePEM)
	if err != nil {
		return nil, nil, err
	}
	publicKey, err := security.ParseRS256PublicKey(publicPEM)
	if err != nil {
		return nil, nil, err
	}
	return privateKey, publicKey, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
