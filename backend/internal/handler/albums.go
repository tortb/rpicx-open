package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/service"
)

type AlbumHandler struct {
	svc *service.AlbumService
}

func NewAlbumHandler(svc *service.AlbumService) *AlbumHandler { return &AlbumHandler{svc: svc} }

func (h *AlbumHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/albums")
	path = strings.TrimPrefix(path, "/")

	switch {
	case path == "" && r.Method == http.MethodGet:
		h.List(w, r, userID)
	case path == "" && r.Method == http.MethodPost:
		h.Create(w, r, userID)
	case strings.HasSuffix(path, "/assets") && r.Method == http.MethodGet:
		h.ListAssets(w, r)
	case strings.HasSuffix(path, "/assets") && r.Method == http.MethodPost:
		h.ManageAssets(w, r, userID)
	case strings.HasSuffix(path, "/collaborators") && r.Method == http.MethodPost:
		h.AddCollaborator(w, r, userID)
	case strings.Contains(path, "/collaborators/") && r.Method == http.MethodDelete:
		h.RemoveCollaborator(w, r, userID)
	default:
		// Parse album ID from path for GET/PUT/DELETE
		albumID, err := uuid.Parse(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			h.Get(w, r, albumID, userID)
		case http.MethodPut:
			h.Update(w, r, albumID, userID)
		case http.MethodDelete:
			h.Delete(w, r, albumID, userID)
		default:
			http.NotFound(w, r)
		}
	}
}

func (h *AlbumHandler) Create(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	a, err := h.svc.Create(r.Context(), userID, input.Name, input.Description)
	if err != nil {
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusCreated, CodeOK, "ok", a)
}

func (h *AlbumHandler) Get(w http.ResponseWriter, r *http.Request, albumID, userID uuid.UUID) {
	a, err := h.svc.Get(r.Context(), albumID, userID)
	if err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "album not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", a)
}

func (h *AlbumHandler) List(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	cursor := r.URL.Query().Get("cursor")
	albums, nextCursor, err := h.svc.List(r.Context(), userID, cursor, 20)
	if err != nil {
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]any{"items": albums, "next_cursor": nextCursor})
}

func (h *AlbumHandler) Update(w http.ResponseWriter, r *http.Request, albumID, userID uuid.UUID) {
	var input struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		IsPublic    *bool   `json:"is_public"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	a, err := h.svc.Update(r.Context(), albumID, userID, input.Name, input.Description, input.IsPublic)
	if err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "album not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", a)
}

func (h *AlbumHandler) Delete(w http.ResponseWriter, r *http.Request, albumID, userID uuid.UUID) {
	if err := h.svc.Delete(r.Context(), albumID, userID); err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "album not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", nil)
}

func parseAlbumIDFromPath(path string) (uuid.UUID, bool) {
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/albums/"), "/")
	if len(parts) < 2 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(parts[0])
	return id, err == nil
}

func (h *AlbumHandler) ManageAssets(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	albumID, ok := parseAlbumIDFromPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var input struct {
		AssetIDs []string `json:"asset_ids"`
		Action   string   `json:"action"` // "add" or "remove"
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	ids := make([]uuid.UUID, 0, len(input.AssetIDs))
	for _, s := range input.AssetIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid asset id: "+s)
			return
		}
		ids = append(ids, id)
	}
	var actionErr error
	switch input.Action {
	case "add":
		actionErr = h.svc.AddAssets(r.Context(), albumID, userID, ids)
	case "remove":
		actionErr = h.svc.RemoveAssets(r.Context(), albumID, userID, ids)
	default:
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "action must be 'add' or 'remove'")
		return
	}
	if actionErr != nil {
		internalAPIError(w, r, actionErr)
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", nil)
}

func (h *AlbumHandler) ListAssets(w http.ResponseWriter, r *http.Request) {
	albumID, ok := parseAlbumIDFromPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	assets, _, err := h.svc.ListAssets(r.Context(), albumID, userID, r.URL.Query().Get("cursor"), 50)
	if err != nil {
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", assets)
}

func (h *AlbumHandler) AddCollaborator(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	albumID, ok := parseAlbumIDFromPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var input struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	collabID, err := uuid.Parse(input.UserID)
	if err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid user_id")
		return
	}
	if input.Role == "" {
		input.Role = "viewer"
	}
	if err := h.svc.AddCollaborator(r.Context(), albumID, userID, collabID, input.Role); err != nil {
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusCreated, CodeOK, "ok", nil)
}

func (h *AlbumHandler) RemoveCollaborator(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	// Path: /api/v1/albums/{albumID}/collaborators/{userID}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/albums/"), "/")
	if len(parts) < 4 || parts[1] != "collaborators" {
		http.NotFound(w, r)
		return
	}
	albumID, err := uuid.Parse(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	collabID, err := uuid.Parse(parts[2])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.svc.RemoveCollaborator(r.Context(), albumID, userID, collabID); err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "collaborator not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", nil)
}
