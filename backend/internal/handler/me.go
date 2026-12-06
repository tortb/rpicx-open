package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

// MeHandler serves the current user's own profile (GET/PUT /api/v1/me).
type MeHandler struct {
	db *gorm.DB
}

func NewMeHandler(db *gorm.DB) (*MeHandler, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &MeHandler{db: db}, nil
}

type meProfile struct {
	ID                string `json:"id"`
	Email             string `json:"email"`
	Nickname          string `json:"nickname"`
	AvatarURL         string `json:"avatar_url"`
	Role              string `json:"role"`
	StorageUsedBytes  int64  `json:"storage_used_bytes"`
	StorageQuotaBytes int64  `json:"storage_quota_bytes"`
	CreatedAt         string `json:"created_at"`
	PreferredLanguage string `json:"preferred_language"`
}

// supportedLanguages 与前端 apps/web/public/locales 下的语言目录保持一致。
var supportedLanguages = map[string]bool{
	"zh-CN": true,
	"zh-TW": true,
	"en":    true,
	"fr":    true,
}

func toMeProfile(u *model.User) meProfile {
	return meProfile{
		ID:                u.ID.String(),
		Email:             u.Email,
		Nickname:          u.Nickname,
		AvatarURL:         u.AvatarURL,
		Role:              u.Role,
		StorageUsedBytes:  u.StorageUsedBytes,
		StorageQuotaBytes: u.StorageQuotaBytes,
		CreatedAt:         u.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		PreferredLanguage: u.PreferredLanguage,
	}
}

func (h *MeHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var user model.User
	if err := h.db.WithContext(r.Context()).Where("id = ?", userID).First(&user).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "user not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", toMeProfile(&user))
}

// Quota 返回当前用户的存储配额与用量。
func (h *MeHandler) Quota(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var user model.User
	if err := h.db.WithContext(r.Context()).Select("storage_quota_bytes", "storage_used_bytes").Where("id = ?", userID).First(&user).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "user not found")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]int64{
		"storage_quota_bytes": user.StorageQuotaBytes,
		"storage_used_bytes":  user.StorageUsedBytes,
	})
}

func (h *MeHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var input struct {
		Nickname          *string `json:"nickname"`
		AvatarURL         *string `json:"avatar_url"`
		PreferredLanguage *string `json:"preferred_language"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	updates := map[string]interface{}{}
	if input.Nickname != nil {
		name := strings.TrimSpace(*input.Nickname)
		if name == "" {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "nickname cannot be empty")
			return
		}
		updates["nickname"] = name
	}
	if input.AvatarURL != nil {
		updates["avatar_url"] = *input.AvatarURL
	}
	if input.PreferredLanguage != nil {
		lang := strings.TrimSpace(*input.PreferredLanguage)
		if lang != "" && !supportedLanguages[lang] {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "unsupported preferred_language")
			return
		}
		updates["preferred_language"] = lang
	}
	if len(updates) == 0 {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "nothing to update")
		return
	}
	if err := h.db.WithContext(r.Context()).Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to update profile")
		return
	}
	var user model.User
	if err := h.db.WithContext(r.Context()).Where("id = ?", userID).First(&user).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load profile")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", toMeProfile(&user))
}
