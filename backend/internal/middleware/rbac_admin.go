package middleware

import (
	"net/http"

	"github.com/rpicx-open/backend/internal/rbac"
)

func RequireSuperAdmin(service *rbac.Service, next http.Handler) http.Handler {
	return RequirePermission(service, "rbac", "write", next)
}
