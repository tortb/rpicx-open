package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/project"
)

// ProjectHandler 项目域 HTTP Handler。
type ProjectHandler struct {
	svc *project.Service
}

func NewProjectHandler(svc *project.Service) *ProjectHandler {
	return &ProjectHandler{svc: svc}
}

// log 写入项目操作日志（由各 handler 在权限校验后调用）。
func (h *ProjectHandler) log(r *http.Request, projectID uuid.UUID, action, resource string, resourceID *uuid.UUID, result, errMsg string) {
	userID, _ := middleware.UserID(r)
	_ = h.svc.Log(r.Context(), project.LogEntry{
		ProjectID:  projectID,
		UserID:     &userID,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		IPAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
		Result:     result,
		Error:      errMsg,
	})
}

func (h *ProjectHandler) ListProjects(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	items, err := h.svc.ListProjects(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list projects")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func (h *ProjectHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	item, err := h.svc.CreateProject(r.Context(), userID, input.Name, input.Slug, input.Description)
	if err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, item.ID, "project.create", "project", &item.ID, "success", "")
	writeJSON(w, http.StatusCreated, item)
}

func (h *ProjectHandler) GetProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	item, role, err := h.svc.GetProject(r.Context(), projectID, userID)
	if err != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"project": item, "role": role})
}

func (h *ProjectHandler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	var input struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.svc.UpdateProject(r.Context(), projectID, userID, input.Name, input.Slug, input.Description); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "project.update", "project", &projectID, "success", "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *ProjectHandler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	if err := h.svc.DeleteProject(r.Context(), projectID, userID); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "project.delete", "project", &projectID, "success", "")
	w.WriteHeader(http.StatusNoContent)
}

// ---- 成员管理 ----

func (h *ProjectHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	items, err := h.svc.ListMembers(r.Context(), projectID, userID)
	if err != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

func (h *ProjectHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	actorID, _ := middleware.UserID(r)
	var input struct {
		UserID uuid.UUID `json:"user_id"`
		Role   string    `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if input.UserID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	if err := h.svc.AddMember(r.Context(), projectID, actorID, input.UserID, input.Role); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "project.member.add", "member", &input.UserID, "success", "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *ProjectHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	actorID, _ := middleware.UserID(r)
	memberUserID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.svc.RemoveMember(r.Context(), projectID, actorID, memberUserID); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "project.member.remove", "member", &memberUserID, "success", "")
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProjectHandler) TransferOwnership(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	currentOwner, _ := middleware.UserID(r)
	newOwner, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.svc.TransferOwnership(r.Context(), projectID, currentOwner, newOwner); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "project.owner.transfer", "member", &newOwner, "success", "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---- 项目日志 ----

func (h *ProjectHandler) ListLogs(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	limit := parseIntQuery(r, "limit", 50)
	offset := parseIntQuery(r, "offset", 0)
	items, total, err := h.svc.ListLogs(r.Context(), projectID, userID, limit, offset)
	if err != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total})
}

func parseIntQuery(r *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return n
}
