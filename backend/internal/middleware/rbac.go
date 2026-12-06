package middleware

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/rbac"
)

func RequirePermission(service *rbac.Service, resource, action string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := UserID(r)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if service == nil {
			writeJSONError(w, http.StatusInternalServerError, "permission service unavailable")
			return
		}
		allowed, err := service.HasPermission(r.Context(), userID, resource, action)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "permission check failed")
			return
		}
		if !allowed {
			writeJSONError(w, http.StatusForbidden, rbac.ErrPermissionDenied.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}

type RBACAdminLookup struct{ Service *rbac.Service }

func (l RBACAdminLookup) Role(userID uuid.UUID) (string, error)  { return l.Service.Role(userID) }
func (l RBACAdminLookup) Enabled(userID uuid.UUID) (bool, error) { return l.Service.Enabled(userID) }
