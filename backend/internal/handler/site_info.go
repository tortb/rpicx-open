package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/siteinfo"
)

// SiteInfoHandler 提供 Spec 13 的公开读取与后台管理接口。
// 认证/权限/限速由 main.go 的中间件链负责；本文件只做参数校验、调用服务与审计。
type SiteInfoHandler struct {
	svc   *siteinfo.Service
	audit *audit.Logger
}

func NewSiteInfoHandler(svc *siteinfo.Service, auditLogger *audit.Logger) *SiteInfoHandler {
	return &SiteInfoHandler{svc: svc, audit: auditLogger}
}

func (h *SiteInfoHandler) log(r *http.Request, action string, resourceID *uuid.UUID, meta map[string]interface{}) {
	if h.audit == nil {
		return
	}
	actor, ok := middleware.UserID(r)
	if !ok {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{
		ActorID:    &actor,
		Action:     action,
		Resource:   "site_info",
		ResourceID: resourceID,
		IPAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
		Metadata:   meta,
	})
}

// ---- 公开接口 ----

func (h *SiteInfoHandler) PublicPayload(w http.ResponseWriter, r *http.Request) {
	payload, err := h.svc.PublicPayload(r.Context())
	if err != nil {
		internalAPIError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeAPIJSON(w, http.StatusOK, payload)
}

func (h *SiteInfoHandler) PublicFile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "file not found")
		return
	}
	file, data, err := h.svc.PublicFile(r.Context(), id)
	if err != nil {
		if errors.Is(err, siteinfo.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "file not found")
			return
		}
		internalAPIError(w, r, err)
		return
	}
	serveSiteFile(w, r, file, data)
}

func serveSiteFile(w http.ResponseWriter, r *http.Request, file *model.SiteFile, data []byte) {
	etag := `"` + file.ID.String() + "-" + strings.TrimSpace(itoa(file.SizeBytes)) + `"`
	if match := r.Header.Get("If-None-Match"); match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(data)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ---- 后台接口：统一入口 ----

func (h *SiteInfoHandler) ServeAdmin(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/site-info")
	path = strings.Trim(path, "/")
	parts := []string{}
	if path != "" {
		parts = strings.Split(path, "/")
	}
	switch {
	case len(parts) == 1 && parts[0] == "profile":
		h.adminProfile(w, r)
	case len(parts) == 1 && parts[0] == "presets":
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": siteinfo.Presets()})
	case len(parts) == 1 && parts[0] == "detect":
		h.adminDetect(w, r)
	case len(parts) == 1 && parts[0] == "qr":
		h.adminUploadQR(w, r)
	case len(parts) >= 2 && parts[0] == "files":
		h.adminRawFile(w, r, parts[1])
	case len(parts) >= 1 && parts[0] == "channels":
		h.adminChannels(w, r, parts[1:])
	default:
		writeAPIError(w, http.StatusNotFound, "not found")
	}
}

func decodeSiteJSON(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json body")
		return false
	}
	return true
}

func writeSiteInfoError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, siteinfo.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, "not found")
	case errors.Is(err, siteinfo.ErrConflict):
		writeAPIError(w, http.StatusConflict, err.Error())
	case errors.Is(err, siteinfo.ErrValidation),
		errors.Is(err, siteinfo.ErrUnknownPlatform),
		errors.Is(err, siteinfo.ErrInvalidValue),
		errors.Is(err, siteinfo.ErrInvalidScheme),
		errors.Is(err, siteinfo.ErrUnsupportedHost),
		errors.Is(err, siteinfo.ErrEmptyValue),
		errors.Is(err, siteinfo.ErrUnableToDetect),
		errors.Is(err, siteinfo.ErrUnsupportedImage),
		errors.Is(err, siteinfo.ErrImageTooLarge),
		errors.Is(err, siteinfo.ErrImageDimensions),
		errors.Is(err, siteinfo.ErrEmptyImage):
		writeAPIError(w, http.StatusBadRequest, err.Error())
	default:
		internalAPIError(w, r, err)
	}
}

// ---- 备案 / 版权 ----

type profileBody struct {
	ICPEnabled         bool              `json:"icp_enabled"`
	ICPNumber          string            `json:"icp_number"`
	PoliceEnabled      bool              `json:"police_enabled"`
	PoliceNumber       string            `json:"police_number"`
	PoliceLinkTemplate string            `json:"police_link_template"`
	Hosts              []string          `json:"hosts"`
	CompanyName        string            `json:"company_name"`
	StartYear          *int              `json:"start_year"`
	Copyright          map[string]string `json:"copyright_i18n"`
}

func (h *SiteInfoHandler) adminProfile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p, err := h.svc.Profile(r.Context())
		if err != nil {
			internalAPIError(w, r, err)
			return
		}
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{
			"profile":                      p,
			"police_code":                  siteinfo.ExtractDigits(p.PoliceNumber),
			"default_police_link_template": siteinfo.DefaultPoliceLinkTemplate,
		})
	case http.MethodPut:
		var body profileBody
		if !decodeSiteJSON(w, r, &body) {
			return
		}
		actor, _ := middleware.UserID(r)
		p, err := h.svc.UpdateProfile(r.Context(), siteinfo.ProfileUpdate{
			ICPEnabled:         body.ICPEnabled,
			ICPNumber:          body.ICPNumber,
			PoliceEnabled:      body.PoliceEnabled,
			PoliceNumber:       body.PoliceNumber,
			PoliceLinkTemplate: body.PoliceLinkTemplate,
			Hosts:              body.Hosts,
			CompanyName:        body.CompanyName,
			StartYear:          body.StartYear,
			Copyright:          body.Copyright,
		}, &actor)
		if err != nil {
			writeSiteInfoError(w, r, err)
			return
		}
		h.log(r, "admin.site_info.profile_update", nil, map[string]interface{}{
			"icp_enabled":    p.ICPEnabled,
			"police_enabled": p.PoliceEnabled,
			"hosts":          strings.Join(siteinfo.SanitizeHosts(body.Hosts), ","),
		})
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{"profile": p, "police_code": p.PoliceCode})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// ---- 联系渠道 ----

type channelBody struct {
	Platform        string            `json:"platform"`
	Value           string            `json:"value"`
	CanonicalURL    string            `json:"canonical_url"`
	QRFileID        *uuid.UUID        `json:"qr_file_id"`
	Enabled         bool              `json:"enabled"`
	ShowOn          []string          `json:"show_on"`
	Locales         []string          `json:"locales"`
	TitleI18N       map[string]string `json:"title_i18n"`
	DescriptionI18N map[string]string `json:"description_i18n"`
}

func (b channelBody) toInput() siteinfo.ChannelInput {
	return siteinfo.ChannelInput{
		Platform:        b.Platform,
		Value:           b.Value,
		CanonicalURL:    b.CanonicalURL,
		QRFileID:        b.QRFileID,
		Enabled:         b.Enabled,
		ShowOn:          b.ShowOn,
		Locales:         b.Locales,
		TitleI18N:       b.TitleI18N,
		DescriptionI18N: b.DescriptionI18N,
	}
}

func (h *SiteInfoHandler) adminChannels(w http.ResponseWriter, r *http.Request, rest []string) {
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, err := h.svc.ListChannels(r.Context())
		if err != nil {
			internalAPIError(w, r, err)
			return
		}
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": items})
	case len(rest) == 0 && r.Method == http.MethodPost:
		var body channelBody
		if !decodeSiteJSON(w, r, &body) {
			return
		}
		actor, _ := middleware.UserID(r)
		ch, err := h.svc.CreateChannel(r.Context(), body.toInput(), &actor)
		if err != nil {
			writeSiteInfoError(w, r, err)
			return
		}
		h.log(r, "admin.site_info.channel_create", &ch.ID, map[string]interface{}{"platform": ch.Platform, "enabled": ch.Enabled})
		writeAPIJSON(w, http.StatusCreated, map[string]interface{}{"channel": ch})
	case len(rest) == 1 && rest[0] == "reorder" && r.Method == http.MethodPost:
		var body struct {
			IDs []uuid.UUID `json:"ids"`
		}
		if !decodeSiteJSON(w, r, &body) {
			return
		}
		if err := h.svc.ReorderChannels(r.Context(), body.IDs); err != nil {
			writeSiteInfoError(w, r, err)
			return
		}
		h.log(r, "admin.site_info.channel_reorder", nil, map[string]interface{}{"count": len(body.IDs)})
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
	case len(rest) == 1:
		id, err := uuid.Parse(rest[0])
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "not found")
			return
		}
		switch r.Method {
		case http.MethodPut:
			var body channelBody
			if !decodeSiteJSON(w, r, &body) {
				return
			}
			actor, _ := middleware.UserID(r)
			ch, err := h.svc.UpdateChannel(r.Context(), id, body.toInput(), &actor)
			if err != nil {
				writeSiteInfoError(w, r, err)
				return
			}
			h.log(r, "admin.site_info.channel_update", &ch.ID, map[string]interface{}{"platform": ch.Platform, "enabled": ch.Enabled})
			writeAPIJSON(w, http.StatusOK, map[string]interface{}{"channel": ch})
		case http.MethodDelete:
			if err := h.svc.DeleteChannel(r.Context(), id); err != nil {
				writeSiteInfoError(w, r, err)
				return
			}
			h.log(r, "admin.site_info.channel_delete", &id, nil)
			writeAPIJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		default:
			writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	default:
		writeAPIError(w, http.StatusNotFound, "not found")
	}
}

func (h *SiteInfoHandler) adminDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Input string `json:"input"`
	}
	if !decodeSiteJSON(w, r, &body) {
		return
	}
	detection, err := siteinfo.Detect(body.Input)
	if err != nil {
		writeSiteInfoError(w, r, err)
		return
	}
	preset, _ := siteinfo.Preset(detection.Platform)
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{
		"detection": detection,
		"preset":    preset,
	})
}

// ---- 二维码与文件 ----

func (h *SiteInfoHandler) adminUploadQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	data, ok := readUploadedFile(w, r, siteinfo.MaxQRBytes)
	if !ok {
		return
	}
	actor, _ := middleware.UserID(r)
	file, err := h.svc.CreateQRFile(r.Context(), data, &actor)
	if err != nil {
		writeSiteInfoError(w, r, err)
		return
	}
	h.log(r, "admin.site_info.qr_upload", &file.ID, map[string]interface{}{"size": file.SizeBytes})
	writeAPIJSON(w, http.StatusCreated, map[string]interface{}{
		"file": file,
		"url":  "/api/v1/site-files/" + file.ID.String(),
	})
}

// adminRawFile 后台预览任意文件（含未发布的资质预览），需要 site_info 权限。
func (h *SiteInfoHandler) adminRawFile(w http.ResponseWriter, r *http.Request, rawID string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "not found")
		return
	}
	file, err := h.svc.File(r.Context(), id)
	if err != nil {
		writeSiteInfoError(w, r, err)
		return
	}
	data, err := h.svc.ReadFile(r.Context(), file)
	if err != nil {
		internalAPIError(w, r, err)
		return
	}
	serveSiteFile(w, r, file, data)
}

func readUploadedFile(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1<<20)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid multipart form")
		return nil, false
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "file field is required")
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "failed to read upload")
		return nil, false
	}
	if int64(len(data)) > maxBytes {
		writeAPIError(w, http.StatusBadRequest, "file too large")
		return nil, false
	}
	return data, true
}
