package middleware

import (
	"net/http"

	"github.com/google/uuid"
)

// TwoFactorPolicy 描述一条「角色白名单 + 管理员强制 2FA」策略。
// AllowedRoles 是允许访问的角色白名单：不在名单内的角色一律 403（fail-closed），
// 名单内的角色还必须已启用 2FA 才能通过。
type TwoFactorPolicy struct {
	AllowedRoles  map[string]bool
	RoleLookup    func(uuid.UUID) (string, error)
	EnabledLookup func(uuid.UUID) (bool, error)
}

func Require2FA(policy TwoFactorPolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := UserID(r)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if policy.RoleLookup == nil || policy.EnabledLookup == nil {
			writeJSONError(w, http.StatusInternalServerError, "2FA policy unavailable")
			return
		}
		role, err := policy.RoleLookup(userID)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !policy.AllowedRoles[role] {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}
		enabled, err := policy.EnabledLookup(userID)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !enabled {
			writeJSONError(w, http.StatusForbidden, "MFA enrollment is required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
