package handler

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/model"
)

// ModerationConfigHandler 内容审核配置管理 HTTP Handler。
type ModerationConfigHandler struct {
	svc *admin.ModerationConfigService
}

func NewModerationConfigHandler(svc *admin.ModerationConfigService) *ModerationConfigHandler {
	return &ModerationConfigHandler{svc: svc}
}

func (h *ModerationConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	configs, err := h.svc.List(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "获取审核配置失败")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": configs})
}

func (h *ModerationConfigHandler) Save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID            string            `json:"id"`
		Provider      string            `json:"provider"`
		Region        string            `json:"region"`
		EndpointType  string            `json:"endpoint_type"`
		Endpoint      string            `json:"endpoint"`
		ImageService  string            `json:"image_service"`
		VideoService  string            `json:"video_service"`
		ReviewImage   bool              `json:"review_image"`
		ReviewVideo   bool              `json:"review_video"`
		MaxFrames     int               `json:"max_frames"`
		FrameInterval int               `json:"frame_interval"`
		OfflineMode   bool              `json:"offline_mode"`
		PollInterval  int               `json:"poll_interval"`
		PollTimeout   int               `json:"poll_timeout"`
		CallbackURL   string            `json:"callback_url"`
		Seed          string            `json:"seed"`
		AliyunUID     string            `json:"aliyun_uid"`
		Enabled       bool              `json:"enabled"`
		Credentials   map[string]string `json:"credentials"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if input.Provider == "" {
		writeAPIError(w, http.StatusBadRequest, "provider is required")
		return
	}
	cfg := &model.ModerationConfig{
		Provider:      input.Provider,
		Region:        input.Region,
		EndpointType:  input.EndpointType,
		Endpoint:      input.Endpoint,
		ImageService:  input.ImageService,
		VideoService:  input.VideoService,
		ReviewImage:   input.ReviewImage,
		ReviewVideo:   input.ReviewVideo,
		MaxFrames:     input.MaxFrames,
		FrameInterval: input.FrameInterval,
		OfflineMode:   input.OfflineMode,
		PollInterval:  input.PollInterval,
		PollTimeout:   input.PollTimeout,
		CallbackURL:   input.CallbackURL,
		Seed:          input.Seed,
		AliyunUID:     input.AliyunUID,
		Enabled:       input.Enabled,
	}
	if input.ID != "" {
		parsedID, err := uuid.Parse(input.ID)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid id")
			return
		}
		cfg.ID = parsedID
	}
	if err := h.svc.Save(r.Context(), cfg, input.Credentials); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, cfg)
}

func (h *ModerationConfigHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ModerationConfigHandler) Test(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.svc.Test(r.Context(), id); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
