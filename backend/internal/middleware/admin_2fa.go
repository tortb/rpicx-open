package middleware

import (
	"net/http"

	"github.com/google/uuid"
)

type Admin2FALookup interface {
	Role(userID uuid.UUID) (string, error)
	Enabled(userID uuid.UUID) (bool, error)
}

// Admin2FA 只放行 admin / super_admin 角色，并要求其已启用 2FA。
// 其他角色（含普通 user）一律 403 —— 不要依赖调用方再补校验。
func Admin2FA(store Admin2FALookup, next http.Handler) http.Handler {
	return Require2FA(TwoFactorPolicy{AllowedRoles: map[string]bool{"admin": true, "super_admin": true}, RoleLookup: store.Role, EnabledLookup: store.Enabled}, next)
}
