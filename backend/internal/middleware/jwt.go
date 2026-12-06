package middleware

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

var ErrInvalidAccessToken = errors.New("invalid access token")

func RequireJWT(secret []byte, issuer string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusUnauthorized, "RS256 public key is required")
	})
}

func RequireJWTWithKeyAndUserStore(publicKey *rsa.PublicKey, issuer string, db *gorm.DB, next http.Handler) http.Handler {
	return RequireJWTWithKey(publicKey, issuer, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, _ := UserID(r)
		var user model.User
		if err := db.WithContext(r.Context()).Select("banned_at", "token_version", "deactivate_status").First(&user, "id = ?", userID).Error; err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if user.BannedAt != nil {
			writeJSONError(w, http.StatusForbidden, "account is banned")
			return
		}
		// 注销流程中的账号同样拒绝（与签发侧 auth.checkAccountUsable 同一口径）。
		if user.DeactivateStatus != "" && user.DeactivateStatus != "none" {
			writeJSONError(w, http.StatusForbidden, "account is banned")
			return
		}
		// 吊销校验：改密 / 全设备登出会递增 token_version，旧 Access Token 携带的 ver
		// 与之不符即立刻失效（无需等待自然过期，安全审查问题 7）。
		if TokenVersion(r) != user.TokenVersion {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		// 按会话吊销（Spec 12 §2.5）：单设备登出只吊销该条链，这里核对链是否仍存活，
		// 使那台设备的 Access Token 立即失效而不牵连其他设备。含 sid 的令牌才需要查；
		// 上线前签发的旧令牌没有 sid，跳过该检查（迁移期不误伤）。
		if sessionID, ok := SessionID(r); ok {
			// 数「仍存活的会话行」而不是把 revoked_at 扫进 *time.Time：列值为 NULL 时
			// database/sql 无法把 NULL 装进 *time.Time，会把正常会话误判成已吊销而全量 401。
			var live int64
			if err := db.WithContext(r.Context()).Model(&model.Session{}).
				Where("id = ? AND user_id = ? AND revoked_at IS NULL", sessionID, userID).
				Count(&live).Error; err != nil || live == 0 {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
		}
		next.ServeHTTP(w, r)
	}))
}

func RequireJWTWithKey(publicKey *rsa.PublicKey, issuer string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 只认 Authorization 头（Spec 12）：曾为 SSE 开放的 ?access_token= 回退已删除，
		// 事件流改为 fetch + ReadableStream 自行携带头部，令牌不再出现在 URL/访问日志/Referer 中。
		raw := bearerToken(r.Header.Get("Authorization"))
		claims := &jwt.MapClaims{}
		token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (interface{}, error) {
			if token.Method != jwt.SigningMethodRS256 {
				return nil, ErrInvalidAccessToken
			}
			return publicKey, nil
		}, jwt.WithIssuer(issuer), jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}))
		if err != nil || token == nil || !token.Valid || claimString(*claims, "type") != "access" {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		userID, err := uuid.Parse(claimString(*claims, "sub"))
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		ctx := context.WithValue(r.Context(), UserIDContextKey, userID)
		ctx = context.WithValue(ctx, tokenVersionContextKey, claimInt(*claims, "ver"))
		if sessionID, err := uuid.Parse(claimString(*claims, "sid")); err == nil {
			ctx = context.WithValue(ctx, sessionIDContextKey, sessionID)
		}
		// 回填给可能的管理面审计中间件（S-28）：鉴权在内侧，外层只能靠预装的指针拿到调用者。
		MarkAdminActor(ctx, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// sessionIDContextKey 承载 Access Token 中的会话链声明（sid，Spec 12）。
const sessionIDContextKey contextKey = "session_id"

// SessionID 返回当前令牌所属的会话链 ID；旧令牌没有 sid 时返回 false。
func SessionID(r *http.Request) (uuid.UUID, bool) {
	id, ok := r.Context().Value(sessionIDContextKey).(uuid.UUID)
	return id, ok
}

// tokenVersionContextKey 承载 Access Token 中的吊销版本号声明（ver）。
const tokenVersionContextKey contextKey = "token_version"

// TokenVersion 返回当前请求 Access Token 携带的吊销版本号，未携带时为 0。
func TokenVersion(r *http.Request) int {
	version, _ := r.Context().Value(tokenVersionContextKey).(int)
	return version
}

func claimString(claims jwt.MapClaims, key string) string {
	value, _ := claims[key].(string)
	return value
}

// claimInt 读取 JWT 中的数字声明。JSON 反序列化后数字为 float64；缺失或类型不符时返回 0
// ——升级前签发的旧 token 不含 ver 声明，与 token_version 默认值 0 一致，不会被误判为已吊销。
func claimInt(claims jwt.MapClaims, key string) int {
	switch value := claims[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}

func AccessTokenFingerprint(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}
