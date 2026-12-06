package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/urlban"
)

// StorageResolver resolves a StorageEngine for a storage config id, mirroring
// storage.Router. It lets the media handler read objects from the storage
// node an asset actually lives on (not only the default one).
type StorageResolver interface {
	Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
	CDNDomain(context.Context, uuid.UUID) (string, error)
	// ServedCDN 只在平台存储上返回可用 CDN，自有存储返回空串（不得绕过审核直连桶）。
	ServedCDN(context.Context, uuid.UUID) (string, error)
	OwnerType(context.Context, uuid.UUID) (string, error)
}

// MediaHandler serves authenticated users' stored media objects (originals and
// derived thumbnails) through the API. It enforces asset ownership so object
// keys cannot be used to read other users' files (IDOR protection).
type MediaHandler struct {
	resolver StorageResolver
	lookup   func(ctx context.Context, assetID, userID uuid.UUID) (*model.Asset, error)
	// canServe 与 /media/ 代理同口径：同一 object_key 下全部资产通过审核才可服务。
	canServe func(ctx context.Context, objectKey string) (bool, error)
	// banCheck 命中 URL 封禁（Spec 02 一），优先级高于审核状态；未注入则跳过该闸门。
	banCheck func(ctx context.Context, path string) (*urlban.Match, error)
}

// SetBanChecker 注入 URL 封禁检查器（由 main 接线 urlban.Service.Check）。
func (h *MediaHandler) SetBanChecker(fn func(ctx context.Context, path string) (*urlban.Match, error)) {
	h.banCheck = fn
}

// NewMediaHandler builds a MediaHandler whose ownership check queries the
// assets table for an asset owned by the current user.
func NewMediaHandler(db *gorm.DB, resolver StorageResolver) (*MediaHandler, error) {
	if db == nil || resolver == nil {
		return nil, errors.New("media handler dependencies are required")
	}
	return &MediaHandler{
		resolver: resolver,
		lookup: func(ctx context.Context, assetID, userID uuid.UUID) (*model.Asset, error) {
			var asset model.Asset
			// Unscoped so trash previews (soft-deleted assets) remain viewable
			// by their owner while ownership is still enforced.
			if err := db.WithContext(ctx).Unscoped().Where("id = ? AND user_id = ?", assetID, userID).First(&asset).Error; err != nil {
				return nil, err
			}
			return &asset, nil
		},
		canServe: func(ctx context.Context, objectKey string) (bool, error) {
			return objectKeyApproved(ctx, db, objectKey)
		},
	}, nil
}

// ServeHTTP handles GET /api/v1/media/{objectKey}. An optional w= query tries
// the derived WebP variant first for bandwidth-efficient grid thumbnails and
// falls back to the original object when the variant is not ready.
func (h *MediaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	objectKey := strings.TrimPrefix(r.URL.Path, "/api/v1/media/")
	if objectKey == "" || strings.Contains(objectKey, "..") {
		http.NotFound(w, r)
		return
	}
	assetID := objectKey
	if i := strings.Index(objectKey, ".derived/"); i > 0 {
		assetID = objectKey[:i]
	}
	id, err := uuid.Parse(assetID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	asset, err := h.lookup(r.Context(), id, userID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// URL 封禁闸门（优先级高于审核状态）：命中即拦，即使该对象审核已通过。
	if h.banCheck != nil {
		match, banErr := h.banCheck(r.Context(), asset.ObjectKey)
		if banErr != nil {
			// B5 修复：封禁判定依赖故障时不得放行——否则管理员按 Spec 02 下的封禁
			// 会在 DB/Redis 抖动期间失效，被举报内容重新可访问。与审核闸门同口径 fail-closed。
			http.Error(w, "ban check unavailable", http.StatusServiceUnavailable)
			return
		}
		if match != nil {
			WriteBlockedPage(w, BlockedContentBanned)
			return
		}
	}
	if !security.IsPubliclyServed(asset.ModerationStatus) {
		WriteBlockedPage(w, BlockedContentRejected)
		return
	}
	// 与 /media/ 代理同口径：同一 object_key（SHA256 去重共享物理文件）下的
	// 任一资产被判定 blocked 时整体拦截，避免经本接口读取违规文件。
	if h.canServe != nil {
		if allowed, allowErr := h.canServe(r.Context(), asset.ObjectKey); allowErr != nil || !allowed {
			WriteBlockedPage(w, BlockedContentRejected)
			return
		}
	}

	// 取字节与判权限同口径：一律用资产库中的 object_key。URL 只承载资产 ID 与其
	// 派生后缀（{assetID} 或 {assetID}.derived/...）；旧实现直接拿 URL 串当读取键，
	// 而真实对象键是 "user/日期/uuid.ext" 形态——判定 key（asset.ObjectKey）与
	// 读取 key（URL 串）不是同一把钥匙，前缀/规范化任何差异都会造成取错对象或 404。
	originalKey := asset.ObjectKey
	suffix := objectKey[len(assetID):]
	serveKey := originalKey + suffix
	if r.URL.Query().Get("w") != "" && suffix == "" {
		serveKey = originalKey + ".derived/image.webp"
	}

	// 如果配置了 CDN 域名，直接 302 跳转到 CDN（自有存储的 CDN 直连用户桶，不参与跳转）
	cdnDomain, _ := h.resolver.ServedCDN(r.Context(), asset.StorageConfigID)
	if cdnDomain != "" {
		cdnDomain = strings.TrimRight(cdnDomain, "/")
		http.Redirect(w, r, "https://"+cdnDomain+"/"+originalKey+suffix, http.StatusFound)
		return
	}

	engine, err := h.resolver.Engine(r.Context(), asset.StorageConfigID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// 视频/大文件 Range 请求优先走引擎的 RangeDownloader（OSS 原生 206），
	// 否则回退 ReadSeeker / 全文输出。
	if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
		if rd, ok := engine.(storage.RangeDownloader); ok {
			body, info, rErr := rd.DownloadRange(r.Context(), serveKey, rangeHeader)
			if rErr == nil {
				defer body.Close()
				w.Header().Set("Accept-Ranges", "bytes")
				if info.Partial {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", info.Start, info.End, info.Total))
					w.Header().Set("Content-Length", strconv.FormatInt(info.End-info.Start+1, 10))
					w.WriteHeader(http.StatusPartialContent)
				} else {
					w.Header().Set("Content-Length", strconv.FormatInt(info.Total, 10))
					w.WriteHeader(http.StatusOK)
				}
				_, _ = io.Copy(w, body)
				return
			}
		}
	}
	reader, err := engine.Download(r.Context(), serveKey)
	statKey := serveKey
	if err != nil {
		// Fall back to the original object when no derived variant exists yet.
		if serveKey != originalKey {
			reader, err = engine.Download(r.Context(), originalKey)
			statKey = originalKey
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer reader.Close()
	// B1 修复：见 media_proxy.go 同款说明——Content-Type 取入库 MIME，不按扩展名推导。
	contentType, forceDownload := safeServeContentType(asset.MIMEType, serveKey)
	w.Header().Set("Content-Type", contentType)
	if forceDownload {
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(serveKey)+`"`)
	}
	// 内容可被审核封禁/删除，故不能再用 1 年 immutable；登录态接口用 private，
	// 避免共享缓存把某个用户的媒体响应复用给他人。
	w.Header().Set("Cache-Control", "private, max-age=300")
	if seeker, ok := reader.(io.ReadSeeker); ok {
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, path.Base(serveKey), asset.CreatedAt, seeker)
		return
	}
	// OSS 流式 body 不可 Seek：用 HeadObject 补 Content-Length，避免响应变成
	// chunked——CDN 缓存 chunked 全文后无法按 Range 切片。
	if stat, ok := engine.(storage.ObjectStat); ok {
		if size, statErr := stat.Stat(r.Context(), statKey); statErr == nil && size >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
	}
	_, _ = io.Copy(w, reader)
}
