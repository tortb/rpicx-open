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

	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/urlban"
)

// MediaProxyHandler serves the unauthenticated /media/{objectKey} route.
// It resolves the object key to its asset so every generated media link works
// regardless of which storage node the file lives on:
//   - OSS/COS/S3 assets with a configured CDN domain are 302-redirected to the
//     CDN URL (so traffic goes through the CDN);
//   - otherwise the object is streamed from the asset's own storage engine
//     (local files included, replacing the old static file server);
type MediaProxyHandler struct {
	resolver StorageResolver
	lookup   func(ctx context.Context, objectKey string) (*model.Asset, error)
	canServe func(ctx context.Context, objectKey string) (bool, error)
	// banCheck 命中 URL 封禁（Spec 02 一），优先级高于审核状态；未注入则跳过该闸门。
	banCheck func(ctx context.Context, path string) (*urlban.Match, error)
}

// SetBanChecker 注入 URL 封禁检查器（由 main 接线 urlban.Service.Check）。
func (h *MediaProxyHandler) SetBanChecker(fn func(ctx context.Context, path string) (*urlban.Match, error)) {
	h.banCheck = fn
}

// NewMediaProxyHandler builds a media proxy that looks up assets by object key.
func NewMediaProxyHandler(db *gorm.DB, resolver StorageResolver) (*MediaProxyHandler, error) {
	if db == nil || resolver == nil {
		return nil, errors.New("media proxy handler dependencies are required")
	}
	return &MediaProxyHandler{
		resolver: resolver,
		lookup: func(ctx context.Context, objectKey string) (*model.Asset, error) {
			var asset model.Asset
			if err := db.WithContext(ctx).Where("object_key = ?", objectKey).First(&asset).Error; err != nil {
				return nil, err
			}
			return &asset, nil
		},
		// SHA256 去重下同一 object_key 可对应多条资产记录；只要其中任意一条
		// 被审核判定 blocked，物理文件即视为违规，应整体拦截访问。
		canServe: func(ctx context.Context, objectKey string) (bool, error) {
			return objectKeyApproved(ctx, db, objectKey)
		},
	}, nil
}

// objectKeysApproved 批量判定多个 object_key 是否"同一物理文件下的全部资产都通过审核"。
// SHA256 去重下多个资产记录共享同一物理文件，任一被判定 blocked 时该文件整体不可服务。
// 必须用 Unscoped：软删除（回收站）不改动物理文件仍存在的事实，否则把违规记录丢进回收站即可绕过拦截。
// 分享相册可能包含大量资产，故用一次分组查询代替逐条 COUNT。
func objectKeysApproved(ctx context.Context, db *gorm.DB, objectKeys []string) (map[string]bool, error) {
	result := make(map[string]bool, len(objectKeys))
	// 空 object_key 必须剔掉：它不是「一个物理文件」，而是一个把所有无 key 记录
	// （如某些 live_photo 合行记录）并成一组的分组键 —— 留着它，跨账号的判定会互相耦合。
	// 剔除后空 key 一律按「不可服务」处理（fail-closed：本就没有对象可取）。
	keys := make([]string, 0, len(objectKeys))
	seen := make(map[string]bool, len(objectKeys))
	for _, key := range objectKeys {
		key = strings.TrimSpace(key)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return result, nil
	}
	var rows []struct {
		ObjectKey string
		Total     int64
		Approved  int64
	}
	err := db.Unscoped().WithContext(ctx).Model(&model.Asset{}).
		Select("object_key, COUNT(*) AS total, SUM(CASE WHEN moderation_status = ? THEN 1 ELSE 0 END) AS approved", security.ModerationApproved).
		Where("object_key IN ?", keys).
		Group("object_key").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ObjectKey] = row.Total > 0 && row.Approved == row.Total
	}
	return result, nil
}

// objectKeyApproved 判定单个 object_key（见 objectKeysApproved）。
func objectKeyApproved(ctx context.Context, db *gorm.DB, objectKey string) (bool, error) {
	approved, err := objectKeysApproved(ctx, db, []string{objectKey})
	return approved[objectKey], err
}

func (h *MediaProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	objectKey := strings.TrimPrefix(r.URL.Path, "/media/")
	objectKey = strings.TrimPrefix(objectKey, "/")
	if objectKey == "" || strings.Contains(objectKey, "..") {
		http.NotFound(w, r)
		return
	}
	// 派生变体（<key>.derived/image.webp）归属同一资产，剥离出原始 object key。
	baseKey := objectKey
	if i := strings.Index(objectKey, ".derived/"); i > 0 {
		baseKey = objectKey[:i]
	}
	asset, err := h.lookup(r.Context(), baseKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// URL 封禁闸门（优先级高于审核状态）：命中即拦，即使该对象审核已通过。
	if h.banCheck != nil {
		match, banErr := h.banCheck(r.Context(), baseKey)
		if banErr != nil {
			// B5 修复：封禁判定故障时 fail-closed，见 media.go 同款说明。
			http.Error(w, "ban check unavailable", http.StatusServiceUnavailable)
			return
		}
		if match != nil {
			WriteBlockedPage(w, BlockedContentBanned)
			return
		}
	}
	// 内容违规拦截：object_key（SHA256 去重共享物理文件）下任一资产被审核
	// 判定 blocked 时整体拦截（图片/视频统一，与分享链接、导出的行为保持一致）。
	if h.canServe == nil {
		if !security.IsPubliclyServed(asset.ModerationStatus) {
			WriteBlockedPage(w, BlockedContentRejected)
			return
		}
	} else if allowed, allowErr := h.canServe(r.Context(), baseKey); allowErr != nil || !allowed {
		WriteBlockedPage(w, BlockedContentRejected)
		return
	}

	// 派生缩略图：请求带 w= 时优先命中 worker 生成的 WebP 变体（仅在资产处理完成
	// status=active 时存在），否则回退原图，避免 302 到不存在的派生对象。
	serveKey := objectKey
	if r.URL.Query().Get("w") != "" && !strings.Contains(objectKey, ".derived/") && asset.Status == "active" {
		serveKey = objectKey + ".derived/image.webp"
	}

	// 统一从资产所在存储引擎流式返回（本地文件 / OSS 私有桶均经 SDK 凭证读取）。
	// 注意：这里不能 302 到 CDN——CDN 已回源到本接口，跳转会导致回源死循环；
	// 用户直接访问 /media/ 与 CDN 回源都经过本代理，blocked 拦截因此对所有入口生效。
	engine, err := h.resolver.Engine(r.Context(), asset.StorageConfigID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// 视频/大文件的 Range 请求（播放 seek、按需缓冲）优先走引擎的
	// RangeDownloader（OSS 等流式存储原生支持），否则回退 ReadSeeker/
	// 全文输出。HEAD 请求不读 body，仅返回状态。
	if r.Method == http.MethodHead {
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusOK)
		return
	}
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
			// Range 下载失败时回退到普通下载流程（保持兼容）。
		}
	}
	reader, err := engine.Download(r.Context(), serveKey)
	statKey := serveKey
	if err != nil {
		// 派生变体未就绪时回退原图。
		if serveKey != objectKey {
			reader, err = engine.Download(r.Context(), objectKey)
			statKey = objectKey
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer reader.Close()
	// B1 修复：Content-Type 只能取入库时按内容魔数判定的 asset.MIMEType，
	// 绝不能再按请求路径的扩展名推导（后缀来自用户文件名，可写成 .html）。
	// 非媒体白名单类型一律 application/octet-stream + 强制下载。
	contentType, forceDownload := safeServeContentType(asset.MIMEType, serveKey)
	w.Header().Set("Content-Type", contentType)
	if forceDownload {
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(serveKey)+`"`)
	}
	// 内容可被审核封禁/删除，故不能再用 1 年 immutable：短 TTL 让下架在 CDN 与浏览器
	// 缓存上快速生效（purge 仅覆盖配置了 CDN 的场景且为尽力而为）。
	w.Header().Set("Cache-Control", "public, max-age=300")
	// 支持 Range 请求（视频拖拽进度条）：本地文件返回 *os.File 满足 io.ReadSeeker，
	// OSS 流式 Body 不可 Seek 时退化为全文输出（CDN 缓存后 Range 由 CDN 层处理）。
	if seeker, ok := reader.(io.ReadSeeker); ok {
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, path.Base(serveKey), asset.CreatedAt, seeker)
		return
	}
	// OSS 流式 body 不可 Seek：用 HeadObject 补 Content-Length，避免响应变成
	// chunked——CDN 缓存 chunked 全文后无法按 Range 切片，
	// 视频/大文件缓存命中时只能拿到 200 全文而无法 206。
	if stat, ok := engine.(storage.ObjectStat); ok {
		if size, statErr := stat.Stat(r.Context(), statKey); statErr == nil && size >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
	}
	_, _ = io.Copy(w, reader)
}

// compile-time check that MediaProxyHandler is a valid http.Handler.
var _ http.Handler = (*MediaProxyHandler)(nil)
