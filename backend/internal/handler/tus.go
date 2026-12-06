package handler

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/upload"
)

type TusHandler struct {
	service        *upload.TusService
	uploads        *upload.Service
	enqueueAsset   AssetEnqueuer
	moderationMode ModerationModeFunc
	pairLivePhoto  func(context.Context, uuid.UUID, string) error
	webhook        func(context.Context, service.WebhookEvent) error
}

func NewTusHandler(service *upload.TusService, uploads ...*upload.Service) *TusHandler {
	h := &TusHandler{service: service}
	if len(uploads) > 0 {
		h.uploads = uploads[0]
	}
	return h
}

// SetAssetEnqueuer 注入异步媒体处理（与 multipart 上传一致，TUS 合并后同样入队）。
func (h *TusHandler) SetAssetEnqueuer(fn AssetEnqueuer) { h.enqueueAsset = fn }

// SetModerationMode 注入审核路径判定，合并响应据此告诉前端要不要等机器审核结论。
func (h *TusHandler) SetModerationMode(fn ModerationModeFunc) { h.moderationMode = fn }

// SetLivePhotoPairer 注入实况照片配对（TUS 合并后同样尝试配对）。
func (h *TusHandler) SetLivePhotoPairer(fn func(context.Context, uuid.UUID, string) error) {
	h.pairLivePhoto = fn
}

// SetWebhook 注入 Webhook 回调（asset.uploaded）。
func (h *TusHandler) SetWebhook(fn func(context.Context, service.WebhookEvent) error) { h.webhook = fn }

// parseTusMetadata 解析 TUS Upload-Metadata 头中的 filename（格式：filename <base64>）。
func parseTusMetadata(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "filename ") {
		if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(trimmed, "filename"))); err == nil {
			return string(decoded)
		}
	}
	return trimmed
}

func (h *TusHandler) Init(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	size, err := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid upload length")
		return
	}
	// 配额预检：在创建 TUS 会话前检查用户是否有足够配额（TUS 支持大文件，
	// 用独立的 TUS 大小上限，避免 1-2GB 视频被 multipart 的 100MB 限制误拒）。
	var storageID *uuid.UUID
	storageConfigID := uuid.Nil
	if h.uploads != nil {
		if err := h.uploads.CheckTUSQuotaFor(r.Context(), userID, size, storageID); err != nil {
			if errors.Is(err, upload.ErrFileTooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, err.Error())
				return
			}
			if writeStorageError(w, err) {
				return
			}
			internalError(w, r, err)
			return
		}
		resolved, targetErr := h.uploads.PrepareTarget(r.Context(), userID, storageID)
		if targetErr != nil {
			if writeStorageError(w, targetErr) {
				return
			}
			internalError(w, r, targetErr)
			return
		}
		storageConfigID = resolved
	}
	filename := parseTusMetadata(r.Header.Get("Upload-Metadata"))
	// 实况照片配对信息（与 multipart 上传的 X-Client-Batch-ID / X-Content-Identifier 一致）
	session, err := h.service.Init(r.Context(), userID, filename, r.Header.Get("Content-Type"),
		r.Header.Get("X-Client-Batch-ID"), r.Header.Get("X-Content-Identifier"), size, 24*time.Hour, storageConfigID)
	if err != nil {
		if errors.Is(err, upload.ErrInvalidUploadMetadata) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		internalError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/upload/tus/"+session.ID)
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.Header().Set("Upload-Offset", "0")
	w.WriteHeader(http.StatusCreated)
}

func (h *TusHandler) Chunk(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := path.Base(r.URL.Path)
	offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid upload offset")
		return
	}
	session, err := h.service.UploadChunk(r.Context(), id, userID, offset, r.Body)
	if err != nil {
		switch {
		case errors.Is(err, upload.ErrUploadNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, upload.ErrOffsetMismatch), errors.Is(err, upload.ErrUploadComplete):
			// TUS 规范：偏移冲突/已传完时返回服务端当前偏移，客户端据此续传或直接进入合并
			w.Header().Set("Upload-Offset", strconv.FormatInt(session.Offset, 10))
			w.Header().Set("Tus-Resumable", "1.0.0")
			writeError(w, http.StatusConflict, err.Error())
		default:
			internalError(w, r, err)
		}
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(session.Offset, 10))
	w.Header().Set("Tus-Resumable", "1.0.0")
	w.WriteHeader(http.StatusNoContent)
}

func (h *TusHandler) Merge(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if h.uploads == nil {
		writeError(w, http.StatusServiceUnavailable, "upload service unavailable")
		return
	}
	id := path.Base(r.URL.Path)
	if strings.HasSuffix(r.URL.Path, "/merge") {
		// /api/v1/upload/tus/{id}/merge —— 取倒数第二段作为 session id
		id = path.Base(strings.TrimSuffix(r.URL.Path, "/merge"))
	}
	var created *model.Asset
	err := h.service.Merge(r.Context(), id, userID, func(ctx context.Context, session upload.TusSession, reader io.Reader) error {
		// 合并必须落在创建会话时解析出的那个存储；旧会话没带这个字段时按默认存储处理
		var sessionStorageID *uuid.UUID
		if parsed, parseErr := uuid.Parse(session.StorageConfigID); parseErr == nil && parsed != uuid.Nil {
			sessionStorageID = &parsed
		}
		asset, storeErr := h.uploads.StoreFromTus(ctx, userID, session.Filename, session.ClientBatchID, session.ContentIdentifier, reader, sessionStorageID)
		if storeErr != nil {
			return storeErr
		}
		created = asset
		return nil
	})
	if err != nil {
		// 区分错误码，前端才能精准自愈：
		//   404 会话不存在/已过期 → 清断点、重开新会话；
		//   409 未传完（offset != size）→ 提示续传；
		//   415/413 媒体类型或大小问题 → 直接提示用户；
		//   其他存储失败 → 500，可重试。
		switch {
		case errors.Is(err, upload.ErrUploadNotFound):
			writeError(w, http.StatusNotFound, "upload not found")
		case errors.Is(err, upload.ErrUploadIncomplete):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, upload.ErrUnsupportedMedia):
			writeError(w, http.StatusUnsupportedMediaType, err.Error())
		case errors.Is(err, upload.ErrFileTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "merge failed")
		}
		return
	}
	if created == nil {
		writeError(w, http.StatusInternalServerError, "merge failed")
		return
	}
	// 与 multipart 上传一致：合并成功后入队处理 / 尝试实况配对 / 发 Webhook
	mode := moderationModeOf(r.Context(), h.moderationMode, created.MediaType)
	if h.enqueueAsset != nil {
		_ = h.enqueueAsset(r.Context(), created.ID.String(), userID.String(), created.MediaType)
	}
	if h.pairLivePhoto != nil && created.ClientBatchID != "" {
		_ = h.pairLivePhoto(r.Context(), userID, created.ClientBatchID)
	}
	if h.webhook != nil {
		_ = h.webhook(r.Context(), service.WebhookEvent{ID: created.ID.String(), Type: "asset.uploaded", AssetID: created.ID.String(), UserID: userID.String(), Timestamp: time.Now().Unix(), Data: map[string]interface{}{"name": created.OriginalName, "mime_type": created.MIMEType}})
	}
	WriteAPIResponse(w, http.StatusCreated, CodeOK, "ok", map[string]interface{}{"asset": created, "moderation_mode": mode})
}
