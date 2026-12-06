package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/rbac"
)

type RBACHandler struct {
	service *rbac.Service
	audit   *audit.Logger
}

func NewRBACHandler(service *rbac.Service, logger *audit.Logger) *RBACHandler {
	return &RBACHandler{service: service, audit: logger}
}
func (h *RBACHandler) log(r *http.Request, action string, id *uuid.UUID, after interface{}) {
	actor, ok := middleware.UserID(r)
	if !ok || h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "rbac", ResourceID: id, IPAddress: clientIP(r), UserAgent: r.UserAgent(), After: after})
}
func (h *RBACHandler) Roles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.service.ListRoles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list roles")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": roles})
}
func (h *RBACHandler) Permissions(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.ListPermissions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list permissions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}
func (h *RBACHandler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	role, err := h.service.CreateRole(r.Context(), input.Name, input.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "rbac.role.create", &role.ID, role)
	writeJSON(w, http.StatusCreated, role)
}
func (h *RBACHandler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/rbac/roles/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid role id")
		return
	}
	if err := h.service.DeleteRole(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "rbac.role.delete", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}
func (h *RBACHandler) DeletePermission(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/rbac/permissions/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid permission id")
		return
	}
	if err := h.service.DeletePermission(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "rbac.permission.delete", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}
func (h *RBACHandler) Action(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 7 {
		writeError(w, http.StatusNotFound, "action not found")
		return
	}
	kind, id, action := parts[4], parts[5], parts[6]
	targetID, err := uuid.Parse(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var input struct {
		PermissionID string `json:"permission_id"`
		RoleID       string `json:"role_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&input)
	switch {
	case kind == "roles" && action == "permissions":
		permissionID, parseErr := uuid.Parse(input.PermissionID)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "invalid permission id")
			return
		}
		err = h.service.AssignPermission(r.Context(), targetID, permissionID)
	case kind == "users" && action == "roles":
		roleID, parseErr := uuid.Parse(input.RoleID)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "invalid role id")
			return
		}
		err = h.service.AssignUserRole(r.Context(), targetID, roleID)
	default:
		writeError(w, http.StatusNotFound, "action not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "rbac.assignment.update", &targetID, input)
	w.WriteHeader(http.StatusNoContent)
}
