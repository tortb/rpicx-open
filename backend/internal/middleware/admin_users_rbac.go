package middleware

import (
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/rbac"
)

func AdminUsersRBAC(service *rbac.Service, handler http.Handler) http.Handler {
	return RequirePermission(service, "user", "read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/admin/users" && r.Method == http.MethodGet {
			handler.ServeHTTP(w, r)
			return
		}
		action := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/users/")
		parts := strings.SplitN(action, "/", 2)
		if len(parts) != 2 {
			writeJSONError(w, http.StatusNotFound, "action not found")
			return
		}
		action = parts[1]
		permission := action
		if action == "ban" || action == "unban" {
			permission = "ban"
		}
		RequirePermission(service, "user", permission, handler).ServeHTTP(w, r)
	}))
}
