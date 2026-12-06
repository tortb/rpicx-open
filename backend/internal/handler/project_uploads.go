package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/project"
)

// CreateUpload 创建上传会话并返回 Presigned URL（浏览器直传对象存储）。
func (h *ProjectHandler) CreateUpload(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	var input struct {
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	presigned, err := h.svc.CreateUpload(r.Context(), projectID, userID, input.Filename, input.ContentType, input.Size)
	if err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "upload.presign", "upload", &presigned.SessionID, "success", "")
	writeJSON(w, http.StatusCreated, presigned)
}

// ConfirmUpload 确认上传完成（幂等）。
func (h *ProjectHandler) ConfirmUpload(w http.ResponseWriter, r *http.Request) {
	projectID, uploadID, ok := h.pathProjectAndID(w, r, "uploadId")
	if !ok {
		return
	}
	userID, _ := middleware.UserID(r)
	session, err := h.svc.ConfirmUpload(r.Context(), projectID, uploadID, userID)
	if err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "upload.confirm", "upload", &uploadID, "success", "")
	writeJSON(w, http.StatusOK, session)
}

// CancelUpload 取消上传会话。
func (h *ProjectHandler) CancelUpload(w http.ResponseWriter, r *http.Request) {
	projectID, uploadID, ok := h.pathProjectAndID(w, r, "uploadId")
	if !ok {
		return
	}
	userID, _ := middleware.UserID(r)
	if err := h.svc.CancelUpload(r.Context(), projectID, uploadID, userID); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "upload.cancel", "upload", &uploadID, "success", "")
	w.WriteHeader(http.StatusNoContent)
}

// ListFiles 列出项目存储中的对象。
func (h *ProjectHandler) ListFiles(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	prefix := r.URL.Query().Get("prefix")
	items, err := h.svc.ListFiles(r.Context(), projectID, userID, prefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

// PresignDownload 生成对象下载签名 URL。
func (h *ProjectHandler) PresignDownload(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	var input struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	presigned, err := h.svc.PresignDownload(r.Context(), projectID, userID, input.Key, 0)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, project.ErrObjectNotApproved) {
			status = http.StatusForbidden
		}
		writeError(w, status, mapProjectError(err))
		return
	}
	writeJSON(w, http.StatusOK, presigned)
}
