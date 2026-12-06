package handler

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/upload"
)

type UploadHandler struct {
	service       *upload.Service
	storage       storage.StorageEngine
	publicBaseURL string
	// cdnResolver 返回默认存储配置的 CDN 基础地址（如 https://cdn.example.com），
	// 未配置 CDN 时返回空串。用于生成真实可用的媒体外链，避免 localhost 直链。
	cdnResolver      func(context.Context) (string, error)
	webhook          func(context.Context, service.WebhookEvent) error
	enqueueAsset     func(context.Context, string, string, string) error
	moderationMode   ModerationModeFunc
	pairLivePhoto    func(context.Context, uuid.UUID, string) error
	splitMotionPhoto func(context.Context, *model.Asset) error // 安卓 Motion Photo 拆分（图片上传后检测）
	// nodes 按 assets.storage_config_id 解析存储实体：自有桶的 CDN 直连用户桶，不能当外链发出去。
	nodes StorageResolver
}

// AssetEnqueuer enqueues an async media-processing task for an uploaded asset.
// Signature: (ctx, assetID, userID, mediaType) — mediaType is "image"/"video".
type AssetEnqueuer func(context.Context, string, string, string) error

// 上传之后的审核路径。machine 表示确实存在机器审核提供方、异步任务会给出结论；
// manual 表示当前部署没配置任何提供方（后台没启用 moderation_configs，也没有
// MODERATION_*/ONNX_* 环境变量），资产只会静静躺在人工审核队列里。
// 前端据此决定要不要等机器审核结论：没有 provider 还假装「正在审核中」会让上传面板
// 白转 90 秒，再显示成成功而文件其实仍不可见（Spec 17 实测）。
const (
	ModerationModeMachine = "machine"
	ModerationModeManual  = "manual"
)

// ModerationModeFunc 报告指定媒体类型（image/video）上传后走哪条审核路径。
type ModerationModeFunc func(ctx context.Context, mediaType string) string

func NewUploadHandler(uploadSvc *upload.Service, engine storage.StorageEngine, publicBaseURL string, webhook ...func(context.Context, service.WebhookEvent) error) *UploadHandler {
	var enqueue func(context.Context, service.WebhookEvent) error
	if len(webhook) > 0 {
		enqueue = webhook[0]
	}
	return &UploadHandler{service: uploadSvc, storage: engine, publicBaseURL: strings.TrimRight(publicBaseURL, "/"), webhook: enqueue}
}

// SetCDNResolver wires the default storage CDN resolver so upload responses
// return real CDN links instead of the local public base URL.
func (h *UploadHandler) SetCDNResolver(fn func(context.Context) (string, error)) { h.cdnResolver = fn }

// SetAssetEnqueuer wires the async media-processing pipeline (thumbnail/video
// transcode, machine moderation) so an uploaded asset is enqueued for
// processing. It is optional: without it uploads stay pending until another
// trigger processes them.
func (h *UploadHandler) SetAssetEnqueuer(fn AssetEnqueuer) { h.enqueueAsset = fn }

// SetModerationMode 注入「本次上传之后审核走哪条路」的判定，用于在上传响应里告诉前端
// 该不该等机器审核结论。未注入时按 machine 处理：保持改造前的行为（前端继续轮询），
// 宁可多等一次轮询，也不能因为漏注入就把「等待审核」的提示关掉。
func (h *UploadHandler) SetModerationMode(fn ModerationModeFunc) { h.moderationMode = fn }

// moderationModeOf 返回该媒体类型的审核路径，未注入判定时回退 machine（见 SetModerationMode）。
func moderationModeOf(ctx context.Context, fn ModerationModeFunc, mediaType string) string {
	if fn == nil {
		return ModerationModeMachine
	}
	if mode := fn(ctx, mediaType); mode != "" {
		return mode
	}
	return ModerationModeMachine
}

func (h *UploadHandler) SetLivePhotoPairer(fn func(context.Context, uuid.UUID, string) error) {
	h.pairLivePhoto = fn
}

// SetMotionPhotoSplitter wires Android motion-photo detection + split
// (single JPEG containing an embedded MP4). Return value: detected & handled.
func (h *UploadHandler) SetMotionPhotoSplitter(fn func(context.Context, *model.Asset) error) {
	h.splitMotionPhoto = fn
}

// SetStorageResolver 注入按存储实体解析的只读器，用于按对象实际所在存储生成外链（Spec 08）。
func (h *UploadHandler) SetStorageResolver(resolver StorageResolver) { h.nodes = resolver }

type uploadItemResponse struct {
	Asset        interface{}         `json:"asset"`
	Deduplicated bool                `json:"deduplicated"`
	Links        service.LinkFormats `json:"links"`
	// ModerationMode 是本次上传之后该资产的审核路径（machine/manual），见 ModerationModeMachine。
	ModerationMode string `json:"moderation_mode"`
}

// uploadErrStatusAndCode 把上传服务的拒绝原因映射成 (HTTP 状态, 稳定错误码)。
// 两个 413 必须分开：「这个文件太大」与「你的空间满了」对应的用户动作完全不同
// （换小文件重传 / 清理或联系管理员扩容），混成一个码前端就只能给一句通用文案。
// 返回 code=0 表示不属于已知细分原因，调用方按状态码兜底映射。
func uploadErrStatusAndCode(err error) (int, int) {
	switch {
	case err == nil:
		return http.StatusBadRequest, 0
	case errors.Is(err, upload.ErrQuotaExceeded):
		return http.StatusRequestEntityTooLarge, CodeStorageQuotaExceeded
	case errors.Is(err, upload.ErrFileTooLarge):
		return http.StatusRequestEntityTooLarge, CodeFileTooLarge
	case errors.Is(err, upload.ErrUnsupportedMedia):
		return http.StatusUnsupportedMediaType, CodeFileTypeForbidden
	case errors.Is(err, service.ErrBlacklisted):
		return http.StatusForbidden, CodeForbidden
	default:
		return http.StatusBadRequest, 0
	}
}

func (h *UploadHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if h.service == nil || h.storage == nil {
		writeError(w, http.StatusInternalServerError, "upload service unavailable")
		return
	}
	var storageID *uuid.UUID
	// 内存阈值调低到 8MB（信息项加固）：超出部分由 multipart 落临时文件，
	// 避免并发上传把整机内存按 100MB/请求的速度吃掉；总量仍受 MaxBytesReader 与单文件上限约束。
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		files = r.MultipartForm.File["file"]
	}
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	results := make([]uploadItemResponse, 0, len(files))
	for _, header := range files {
		result, err := h.uploadOne(r, userID, header, storageID)
		if err != nil {
			// 存储选择类错误有各自的语义（权益/权限/桶不可达），不能被一概压成 400
			if writeStorageError(w, err) {
				return
			}
			status, code := uploadErrStatusAndCode(err)
			if code == 0 {
				writeError(w, status, err.Error())
			} else {
				writeErrorWithCode(w, status, code, err.Error())
			}
			return
		}
		linkURL, err := h.assetURL(r, result.Asset)
		if err != nil {
			internalError(w, r, err)
			return
		}
		links, err := service.GenerateLinkFormats(linkURL, result.Asset.OriginalName)
		if err != nil {
			internalError(w, r, err)
			return
		}
		results = append(results, uploadItemResponse{
			Asset: result.Asset, Deduplicated: result.Deduplicated, Links: links,
			ModerationMode: moderationModeOf(r.Context(), h.moderationMode, result.Asset.MediaType),
		})
		if !result.Deduplicated {
			if h.enqueueAsset != nil {
				_ = h.enqueueAsset(r.Context(), result.Asset.ID.String(), userID.String(), result.Asset.MediaType)
			}
			if h.pairLivePhoto != nil && result.Asset.ClientBatchID != "" {
				_ = h.pairLivePhoto(r.Context(), userID, result.Asset.ClientBatchID)
			}
			// 安卓 Motion Photo 检测与拆分（单 JPEG 内嵌 MP4 → live_photo + video）
			if h.splitMotionPhoto != nil && result.Asset.MediaType == "image" {
				_ = h.splitMotionPhoto(r.Context(), result.Asset)
			}
			if h.webhook != nil {
				_ = h.webhook(r.Context(), service.WebhookEvent{ID: result.Asset.ID.String(), Type: "asset.uploaded", AssetID: result.Asset.ID.String(), UserID: userID.String(), Timestamp: time.Now().Unix(), Data: map[string]interface{}{"name": result.Asset.OriginalName, "mime_type": result.Asset.MIMEType}})
			}
		}
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"items": results})
}

// assetURL 按对象实际所在的存储实体生成外链。默认存储的 CDN 域名下并没有自有桶的对象，
// 所以不能一律用默认配置的 CDN；自有桶更是只能给出由后端按审核状态放行或 403 的代理路径。
// 审核未通过时一律返回代理路径（含预签名与本地基地址分支）：CDN/桶直链与预签名 URL
// 一旦发出去就绕过后端的审核与封禁判定，并被 CDN 边缘缓存（S-42）。
func (h *UploadHandler) assetURL(r *http.Request, asset *model.Asset) (string, error) {
	if !security.IsPubliclyServed(asset.ModerationStatus) {
		return h.mediaProxyURL(asset.ObjectKey), nil
	}
	if h.nodes != nil && asset.StorageConfigID != uuid.Nil {
		if cdn, err := h.nodes.ServedCDN(r.Context(), asset.StorageConfigID); err == nil && cdn != "" {
			return strings.TrimRight(cdn, "/") + "/" + asset.ObjectKey, nil
		}
	}
	// 优先返回默认存储配置的 CDN 外链（真实可用），未配置 CDN 时回退到本地基地址。
	if h.cdnResolver != nil {
		if base, err := h.cdnResolver(r.Context()); err == nil && base != "" {
			return strings.TrimRight(base, "/") + "/" + asset.ObjectKey, nil
		}
	}
	if h.publicBaseURL != "" {
		return h.publicBaseURL + "/" + asset.ObjectKey, nil
	}
	return h.storage.GetPresignedURL(r.Context(), asset.ObjectKey, 3600)
}

// mediaProxyURL 后端媒体代理路径：由它决定放行还是 403，用户拿不到桶的直连地址。
func (h *UploadHandler) mediaProxyURL(objectKey string) string {
	if h.publicBaseURL == "" {
		return "/media/" + objectKey
	}
	return h.publicBaseURL + "/media/" + objectKey
}

func (h *UploadHandler) uploadOne(r *http.Request, userID uuid.UUID, header *multipart.FileHeader, storageID *uuid.UUID) (upload.Result, error) {
	file, err := header.Open()
	if err != nil {
		return upload.Result{}, err
	}
	defer file.Close()
	return h.service.UploadWithMetadata(r.Context(), userID, file, header, r.Header.Get("X-Client-Batch-ID"), r.Header.Get("X-Content-Identifier"), storageID)
}
