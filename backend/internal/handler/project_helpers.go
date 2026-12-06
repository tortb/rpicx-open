package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dest interface{}) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	if err := dec.Decode(dest); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return err
	}
	return nil
}

func actorOrSystem(r *http.Request) string {
	if id, ok := middleware.UserID(r); ok {
		return id.String()
	}
	return "system"
}

func (h *ProjectHandler) pathProjectAndID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, uuid.UUID, bool) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, uuid.Nil, false
	}
	return projectID, id, true
}

// writeStorageError 处理存储删除守卫（存储上仍有文件时返回 409）。
func writeStorageError(w http.ResponseWriter, err error) bool {
	if err != nil && strings.Contains(err.Error(), "仍有") {
		writeError(w, http.StatusConflict, err.Error())
		return true
	}
	return false
}
