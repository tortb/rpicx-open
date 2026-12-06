package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
)

type AdminUsersHandler struct {
	service *admin.UserService
	audit   *audit.Logger
}

func NewAdminUsersHandler(service *admin.UserService, logger ...*audit.Logger) *AdminUsersHandler {
	var auditLogger *audit.Logger
	if len(logger) > 0 {
		auditLogger = logger[0]
	}
	return &AdminUsersHandler{service: service, audit: auditLogger}
}
func (h *AdminUsersHandler) log(r *http.Request, action string, resourceID *uuid.UUID, after interface{}) {
	if h.audit == nil {
		return
	}
	actor, ok := middleware.UserID(r)
	if !ok {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "user", ResourceID: resourceID, IPAddress: clientIP(r), UserAgent: r.UserAgent(), After: after})
}

var errForbidden = errors.New("forbidden")

// roleRank 返回角色权限层级，用于校验管理员不得操作同级或更高权限的账号。
func roleRank(role string) int {
	switch role {
	case "super_admin":
		return 2
	case "admin":
		return 1
	default:
		return 0
	}
}

// ensureCanManage 校验调用者是否有权操作目标账号：super_admin 可操作任意账号，
// 其他管理员只能操作权限严格更低的账号，避免管理员越权重置/封禁更高权限账号（提权）。

// ensureCanChangeRole 校验「把 target 改成 newRole」这一动作本身是否被允许（F1 修复）。
// 与 ensureCanManage 的区别：
//  1. 禁止对自己改角色——否则任何持有 user:role 的 admin 都能把自己升为 super_admin，
//     而 super_admin 一旦到手，层级比较就不再约束他。
//  2. 授予的角色秩不得超过操作者自身秩——否则 admin 可把任意普通用户造成 super_admin。
//     super_admin 只有 super_admin 能授予。
//  3. 其余仍沿用 ensureCanManage 的账号层级约束。
func (h *AdminUsersHandler) ensureCanChangeRole(r *http.Request, targetID uuid.UUID, newRole string) error {
	actorID, ok := middleware.UserID(r)
	if !ok {
		return errForbidden
	}
	if actorID == targetID {
		return errForbidden
	}
	actor, err := h.service.GetDetail(r.Context(), actorID)
	if err != nil {
		return errForbidden
	}
	if roleRank(newRole) > roleRank(actor.Role) {
		return errForbidden
	}
	return h.ensureCanManage(r, targetID)
}

func (h *AdminUsersHandler) ensureCanManage(r *http.Request, targetID uuid.UUID) error {
	actorID, ok := middleware.UserID(r)
	if !ok {
		return errForbidden
	}
	if actorID == targetID {
		return nil
	}
	actor, err := h.service.GetDetail(r.Context(), actorID)
	if err != nil {
		return errForbidden
	}
	if actor.Role == "super_admin" {
		return nil
	}
	target, err := h.service.GetDetail(r.Context(), targetID)
	if err != nil {
		return err
	}
	if roleRank(actor.Role) > roleRank(target.Role) {
		return nil
	}
	return errForbidden
}

func (h *AdminUsersHandler) List(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	users, cursor, err := h.service.List(r.Context(), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid pagination")
		return
	}
	h.log(r, audit.ActionAdminUserList, nil, map[string]interface{}{"count": len(users)})
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": users, "next_cursor": cursor})
}
func (h *AdminUsersHandler) Action(w http.ResponseWriter, r *http.Request) {
	// 路径形如 /api/v1/admin/users/{id}/{action}，必须先按 "/" 拆出 id，
	// 不能把整个剩余路径（含 action 后缀）直接丢给 uuid.Parse。
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/users/")
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "action not found")
		return
	}
	id, err := uuid.Parse(parts[0])
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	// 角色层级校验：防止权限较低的管理员越权操作更高权限账号（提权）。
	if err := h.ensureCanManage(r, id); err != nil {
		if errors.Is(err, admin.ErrUserNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusForbidden, "无权操作该账号")
		return
	}
	action := parts[1]
	switch action {
	case "ban", "unban":
		var input struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&input)
		err = h.service.SetBan(r.Context(), id, input.Reason, action == "ban")
	case "role":
		var input struct {
			Role string `json:"role"`
		}
		if decodeErr := json.NewDecoder(r.Body).Decode(&input); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		// F1 修复：角色变更是**提权**动作，必须按「要授予的角色」判定层级，
		// 且不允许对自己执行。外层 ensureCanManage 只比较目标「当前」角色，
		// admin 借此可把任意普通用户（或自己）写成 super_admin。
		if err = h.ensureCanChangeRole(r, id, input.Role); err == nil {
			err = h.service.SetRole(r.Context(), id, input.Role)
		}
	case "logout":
		err = h.service.RevokeSessions(r.Context(), id)
	case "email":
		var input struct {
			Email string `json:"email"`
		}
		if decodeErr := json.NewDecoder(r.Body).Decode(&input); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		err = h.service.SetEmail(r.Context(), id, input.Email)
	case "force-password-reset":
		err = h.service.ForcePasswordReset(r.Context(), id)
	case "storage-quota":
		var input struct {
			QuotaBytes int64 `json:"quota_bytes"`
		}
		if decodeErr := json.NewDecoder(r.Body).Decode(&input); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		err = h.service.SetStorageQuota(r.Context(), id, input.QuotaBytes)
	case "deactivate/approve":
		err = h.service.ApproveDeactivate(r.Context(), id)
	case "deactivate/reject":
		err = h.service.RejectDeactivate(r.Context(), id)
	default:
		writeError(w, http.StatusNotFound, "action not found")
		return
	}
	if errors.Is(err, admin.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	actionName := audit.ActionAdminUserLogout
	if action == "ban" {
		actionName = audit.ActionAdminUserBan
	}
	if action == "unban" {
		actionName = audit.ActionAdminUserUnban
	}
	if action == "role" {
		actionName = audit.ActionAdminUserRole
	}
	if action == "email" {
		actionName = audit.ActionAdminUserEmail
	}
	if action == "force-password-reset" {
		actionName = audit.ActionAdminUserPasswordReset
	}
	if action == "storage-quota" {
		actionName = audit.ActionAdminUserStorageQuota
	}
	if strings.HasPrefix(action, "deactivate/") {
		actionName = audit.ActionAdminUserDeactivate
	}
	h.log(r, actionName, &id, map[string]interface{}{"action": action})
	w.WriteHeader(http.StatusNoContent)
}
