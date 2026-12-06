package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/worker"
)

// AssetsHandler serves authenticated users' own assets: detail lookup and
// soft-delete (trash). Ownership is enforced with middleware.EnsureOwner so a
// caller cannot act on another user's assets (IDOR protection, BE-9.5).
type AssetsHandler struct {
	db       *gorm.DB
	webhook  func(context.Context, service.WebhookEvent) error
	audit    *audit.Logger
	resolver StorageResolver
}

func NewAssetsHandler(db *gorm.DB, webhook ...func(context.Context, service.WebhookEvent) error) *AssetsHandler {
	var enqueue func(context.Context, service.WebhookEvent) error
	if len(webhook) > 0 {
		enqueue = webhook[0]
	}
	return &AssetsHandler{db: db, webhook: enqueue}
}

// SetAudit wires an audit logger so destructive operations are recorded.
func (h *AssetsHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

// SetStorageResolver wires the storage router so empty-trash can remove the
// underlying objects (not just the DB rows). Bound late because the router is
// constructed after the assets handler.
func (h *AssetsHandler) SetStorageResolver(resolver StorageResolver) { h.resolver = resolver }

// Search 文件搜索：按文件名（original_name ILIKE）+ 媒体类型过滤（JWT 登录用户）。
// GET /api/v1/assets/search?q=&media_type=&limit=
func (h *AssetsHandler) Search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	mediaType := strings.TrimSpace(r.URL.Query().Get("media_type"))
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 200 {
			limit = n
		}
	}
	query := h.db.WithContext(r.Context()).
		Where("user_id = ? AND deleted_at IS NULL", userID)
	if q != "" {
		like := "%" + q + "%"
		query = query.Where("original_name ILIKE ? OR object_key ILIKE ?", like, like)
	}
	if mediaType != "" {
		query = query.Where("media_type = ?", mediaType)
	}
	var assets []model.Asset
	if err := query.Order("COALESCE(shot_at, created_at) DESC, created_at DESC").Limit(limit).Find(&assets).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to search assets")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"items": assets})
}

func (h *AssetsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	idText := strings.TrimPrefix(r.URL.Path, "/api/v1/assets/")
	idText = strings.TrimSuffix(idText, "/")
	restoring := strings.HasSuffix(idText, "/restore")
	permanent := strings.HasSuffix(idText, "/permanent")
	if restoring {
		idText = strings.TrimSuffix(idText, "/restore")
	} else if permanent {
		idText = strings.TrimSuffix(idText, "/permanent")
	}
	assetID, err := uuid.Parse(idText)
	if err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid asset id")
		return
	}
	switch {
	case r.Method == http.MethodGet:
		h.Get(w, r, assetID)
	case r.Method == http.MethodDelete && permanent:
		h.PermanentDelete(w, r, assetID)
	case r.Method == http.MethodDelete:
		h.Delete(w, r, assetID)
	case r.Method == http.MethodPost && restoring:
		h.Restore(w, r, assetID)
	default:
		WriteAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "method not allowed")
	}
}

func (h *AssetsHandler) loadOwned(r *http.Request, assetID uuid.UUID) (*model.Asset, error) {
	userID, ok := middleware.UserID(r)
	if !ok {
		return nil, errors.New("unauthorized")
	}
	var asset model.Asset
	if err := h.db.WithContext(r.Context()).Where("id = ?", assetID).First(&asset).Error; err != nil {
		return nil, err
	}
	if err := middleware.EnsureOwner(userID, asset.UserID); err != nil {
		return nil, err
	}
	return &asset, nil
}

// hasDerivedPlaylist 检查 worker 是否已为该资产生成 HLS 播放列表（m3u8 存在）。
func (h *AssetsHandler) hasDerivedPlaylist(ctx context.Context, asset *model.Asset) bool {
	if h.resolver == nil {
		return false
	}
	engine, err := h.resolver.Engine(ctx, asset.StorageConfigID)
	if err != nil {
		return false
	}
	rc, err := engine.Download(ctx, asset.ObjectKey+".derived/index.m3u8")
	if err != nil {
		return false
	}
	_ = rc.Close()
	return true
}

// neighbors 返回时间线排序（COALESCE(shot_at, created_at) DESC）下
// 当前资产的前一个 / 后一个资产 ID；已到边界时对应 ID 为空字符串。
// 排序与 timeline 接口保持一致，shot_at/created_at 相同用 id 兜底稳定顺序。
func (h *AssetsHandler) neighbors(ctx context.Context, userID, assetID uuid.UUID, asset *model.Asset) (prevID, nextID string) {
	sk := asset.CreatedAt
	if asset.ShotAt != nil {
		sk = *asset.ShotAt
	}
	ca := asset.CreatedAt
	base := `SELECT id::text FROM assets
		WHERE user_id = ? AND deleted_at IS NULL
		  AND (COALESCE(shot_at, created_at) %s
		       OR (COALESCE(shot_at, created_at) = ? AND (created_at %s OR (created_at = ? AND id::text %s))))
		ORDER BY %s
		LIMIT 1`
	// 下一个（序列中更旧的）：时间更早，或同刻但 created_at/id 更小
	// 注意 %s 本身已包含操作符与占位符（如 "< ?"），不能再附加多余的 " ?"，
	// 否则占位符数量与参数不匹配，Postgres 报 syntax error at or near ")"。
	var ids []string
	if err := h.db.WithContext(ctx).Raw(
		fmt.Sprintf(base, "< ?", "< ?", "< ?", "COALESCE(shot_at, created_at) DESC, created_at DESC, id DESC"),
		userID, sk, sk, ca, ca, assetID,
	).Scan(&ids).Error; err == nil && len(ids) > 0 {
		nextID = ids[0]
	}
	// 上一个（序列中更新的）：时间更晚，或同刻但 created_at/id 更大
	if err := h.db.WithContext(ctx).Raw(
		fmt.Sprintf(base, "> ?", "> ?", "> ?", "COALESCE(shot_at, created_at) ASC, created_at ASC, id ASC"),
		userID, sk, sk, ca, ca, assetID,
	).Scan(&ids).Error; err == nil && len(ids) > 0 {
		prevID = ids[0]
	}
	return prevID, nextID
}

// mediaURL 返回资产的完整媒体 URL：已过审且平台存储配了 CDN 域名时优先使用 CDN 地址，
// 否则返回相对路径 /media/{objectKey}（由前端补全后端 origin）。
// 自有存储一律走 /media/ 代理：它的 cdn_domain 直连用户自己的桶，
// 直发出去等于让未过审对象可以被任意持有 URL 的人取回。
// 审核未通过时即使是平台 CDN 也只能给代理路径：CDN/桶直链一旦发出就永久可取回
// 并被边缘缓存，后端再也判不了审核与封禁（S-42）。代理每次请求都重判，
// 与 Spec 06「审核中本人也取不到媒体」的口径一致。
func (h *AssetsHandler) mediaURL(ctx context.Context, asset *model.Asset) string {
	if h.resolver != nil && security.IsPubliclyServed(asset.ModerationStatus) {
		if cdn, err := h.resolver.ServedCDN(ctx, asset.StorageConfigID); err == nil && cdn != "" {
			return "https://" + strings.TrimRight(cdn, "/") + "/" + asset.ObjectKey
		}
	}
	return "/media/" + asset.ObjectKey
}

// Get returns the asset plus its media metadata and a media URL. For videos an
// HLS playlist URL is included when the derived variant may exist; for Live
// Photos the paired motion video URL is returned so the viewer can play it.
// prev_asset_id / next_asset_id 用于详情页左右切换（排序与时间线一致），
// 每次切换都会随详情重新返回，保证任意资产都能继续向前/向后浏览。
func (h *AssetsHandler) Get(w http.ResponseWriter, r *http.Request, assetID uuid.UUID) {
	asset, err := h.loadOwned(r, assetID)
	if err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "asset not found")
		return
	}
	var metadata model.MediaMetadata
	if err := h.db.WithContext(r.Context()).Where("asset_id = ?", assetID).First(&metadata).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load metadata")
		return
	}
	data := map[string]interface{}{
		"asset":    asset,
		"metadata": metadata,
		"url":      h.mediaURL(r.Context(), asset),
	}
	// 相邻资产（时间线排序：COALESCE(shot_at, created_at) DESC）
	if userID, ok := middleware.UserID(r); ok {
		prevID, nextID := h.neighbors(r.Context(), userID, assetID, asset)
		if prevID != "" {
			data["prev_asset_id"] = prevID
		}
		if nextID != "" {
			data["next_asset_id"] = nextID
		}
	}
	if asset.MediaType == "video" {
		// 仅在 worker 已生成转码播放列表时返回 hls_url（m3u8 实际存在），
		// 否则前端会请求一个 404 的 m3u8，在部分浏览器（Edge）上无法可靠回退。
		if h.hasDerivedPlaylist(r.Context(), asset) {
			data["hls_url"] = h.mediaURL(r.Context(), asset) + ".derived/index.m3u8"
		}
	}
	if asset.MediaType == "live_photo" {
		var part model.LivePhotoPart
		if err := h.db.WithContext(r.Context()).Where("live_asset_id = ? AND role = 'motion'", assetID).First(&part).Error; err == nil {
			var motion model.Asset
			if err := h.db.WithContext(r.Context()).Where("id = ?", part.AssetID).First(&motion).Error; err == nil {
				data["live_photo_motion_url"] = h.mediaURL(r.Context(), &motion)
			}
		}
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", data)
}

// Delete soft-deletes the asset so it lands in the trash (restorable state),
// and fires the asset.deleted webhook.
func (h *AssetsHandler) Delete(w http.ResponseWriter, r *http.Request, assetID uuid.UUID) {
	asset, err := h.loadOwned(r, assetID)
	if err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "asset not found")
		return
	}
	if err := h.db.WithContext(r.Context()).Delete(asset).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to delete asset")
		return
	}
	h.db.WithContext(r.Context()).Model(&model.User{}).Where("id = ?", asset.UserID).
		Update("storage_used_bytes", gorm.Expr("GREATEST(storage_used_bytes - ?, 0)", asset.SizeBytes))
	if h.audit != nil {
		userID, _ := middleware.UserID(r)
		_ = h.audit.Log(r.Context(), audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionAssetDelete,
			Resource:   "asset",
			ResourceID: &asset.ID,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
			Metadata:   map[string]string{"object_key": asset.ObjectKey},
		})
	}
	if h.webhook != nil {
		_ = h.webhook(r.Context(), service.WebhookEvent{
			ID:        asset.ID.String(),
			Type:      "asset.deleted",
			AssetID:   asset.ID.String(),
			UserID:    asset.UserID.String(),
			Timestamp: time.Now().Unix(),
			Data:      map[string]interface{}{"object_key": asset.ObjectKey},
		})
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"deleted": true})
}

// Restore brings a soft-deleted asset back from the trash.
func (h *AssetsHandler) Restore(w http.ResponseWriter, r *http.Request, assetID uuid.UUID) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var asset model.Asset
	// Unscoped so the soft-deleted row is reachable.
	if err := h.db.WithContext(r.Context()).Unscoped().Where("id = ?", assetID).First(&asset).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "asset not found")
		return
	}
	if err := middleware.EnsureOwner(userID, asset.UserID); err != nil {
		WriteAPIError(w, http.StatusForbidden, CodeForbidden, "forbidden")
		return
	}
	if !asset.DeletedAt.Valid {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "asset is not in trash")
		return
	}
	if err := h.db.WithContext(r.Context()).Unscoped().Model(&asset).Update("deleted_at", nil).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to restore asset")
		return
	}
	h.db.WithContext(r.Context()).Model(&model.User{}).Where("id = ?", userID).
		Update("storage_used_bytes", gorm.Expr("storage_used_bytes + ?", asset.SizeBytes))
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"restored": true})
}

type trashItem struct {
	Asset     model.Asset `json:"asset"`
	DeletedAt string      `json:"deleted_at"`
	DaysLeft  int         `json:"days_left"`
}

// ListTrash returns the current user's soft-deleted assets with days left
// before permanent cleanup (30 days retention).
func (h *AssetsHandler) ListTrash(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var assets []model.Asset
	if err := h.db.WithContext(r.Context()).Unscoped().
		Where("user_id = ? AND deleted_at IS NOT NULL", userID).
		Order("deleted_at DESC").
		Limit(100).Find(&assets).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load trash")
		return
	}
	// 回收站同样要标明文件实际所在的存储（永久删除是按存储节点逐个清理的）
	items := make([]trashItem, 0, len(assets))
	for _, a := range assets {
		deletedAt := a.DeletedAt.Time
		daysLeft := 30 - int(time.Since(deletedAt).Hours()/24)
		if daysLeft < 0 {
			daysLeft = 0
		}
		items = append(items, trashItem{Asset: a, DeletedAt: deletedAt.Format(time.RFC3339), DaysLeft: daysLeft})
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"items": items})
}

// objectStillReferenced 判断物理对象是否仍被其他 asset 行（含回收站里的软删行）引用。
// SHA256 去重让多个 asset 共享同一对象，生命周期必须跟随最后一个引用者（审查 M2）；
// 查询出错时按“仍被引用”处理，宁可留下孤儿对象也不误删他人文件。
func (h *AssetsHandler) objectStillReferenced(ctx context.Context, asset model.Asset) bool {
	var refs int64
	err := h.db.WithContext(ctx).Unscoped().Model(&model.Asset{}).
		Where("object_key = ? AND storage_config_id = ?", asset.ObjectKey, asset.StorageConfigID).
		Count(&refs).Error
	return err != nil || refs > 0
}

// EmptyTrash permanently deletes every asset in the caller's trash: storage
// objects (original + derived variants) first, then the DB rows. A single
// asset is skipped (with its object) only when its DB row cannot be removed.
func (h *AssetsHandler) EmptyTrash(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var assets []model.Asset
	if err := h.db.WithContext(r.Context()).Unscoped().
		Where("user_id = ? AND deleted_at IS NOT NULL", userID).
		Order("deleted_at DESC").
		Find(&assets).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load trash")
		return
	}
	deleted := 0
	for i := range assets {
		asset := assets[i]
		// 先删数据库记录，成功后再删存储文件，避免先删文件后 DB 删除失败导致
		// 回收站中显示已删除记录但图片 404（孤记录）。
		if err := h.db.WithContext(r.Context()).Unscoped().Delete(&asset).Error; err != nil {
			continue
		}
		if h.resolver != nil && !h.objectStillReferenced(r.Context(), asset) {
			if engine, err := h.resolver.Engine(r.Context(), asset.StorageConfigID); err == nil {
				_ = engine.Delete(r.Context(), asset.ObjectKey)
				for _, name := range worker.DerivedObjects {
					_ = engine.Delete(r.Context(), asset.ObjectKey+".derived/"+name)
				}
			}
		}
		if h.audit != nil {
			_ = h.audit.Log(r.Context(), audit.Entry{
				ActorID:    &userID,
				Action:     audit.ActionAssetDelete,
				Resource:   "asset",
				ResourceID: &asset.ID,
				IPAddress:  clientIP(r),
				UserAgent:  r.UserAgent(),
				Metadata:   map[string]string{"object_key": asset.ObjectKey, "permanent": "true"},
			})
		}
		deleted++
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"deleted": deleted})
}

// PermanentDelete permanently deletes a single trashed asset from storage and DB.
func (h *AssetsHandler) PermanentDelete(w http.ResponseWriter, r *http.Request, assetID uuid.UUID) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var asset model.Asset
	if err := h.db.WithContext(r.Context()).Unscoped().Where("id = ? AND user_id = ? AND deleted_at IS NOT NULL", assetID, userID).First(&asset).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "asset not found in trash")
		return
	}
	// 先删数据库记录，成功后再删存储文件，避免先删文件后 DB 删除失败导致
	// 回收站中显示已删除记录但图片 404（孤记录）。
	if err := h.db.WithContext(r.Context()).Unscoped().Delete(&asset).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "permanent delete failed")
		return
	}
	if h.resolver != nil && !h.objectStillReferenced(r.Context(), asset) {
		if engine, err := h.resolver.Engine(r.Context(), asset.StorageConfigID); err == nil {
			_ = engine.Delete(r.Context(), asset.ObjectKey)
			for _, name := range worker.DerivedObjects {
				_ = engine.Delete(r.Context(), asset.ObjectKey+".derived/"+name)
			}
		}
	}
	if h.audit != nil {
		_ = h.audit.Log(r.Context(), audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionAssetDelete,
			Resource:   "asset",
			ResourceID: &assetID,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
			Metadata:   map[string]string{"object_key": asset.ObjectKey, "permanent": "true"},
		})
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"deleted": true})
}
