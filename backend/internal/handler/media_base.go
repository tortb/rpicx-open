package handler

import (
	"net/http"
	"path"
	"strings"

	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// inlineableMediaTypes 是允许在站内**内联**呈现的类型白名单（B1 修复）。
// 判定依据只能是「入库时由内容魔数得到的 asset.MIMEType」，绝不能用请求路径的扩展名推导：
// 对象 key 的后缀取自用户文件名（storage/objectkey.go 仅做字符集过滤，`.html`/`.js` 都能通过），
// 而真实内容由 file_validate.go 按魔数判定，两者可以不一致——
// 「GIF 魔数 + 尾部 HTML/JS」命名 x.html 若按扩展名下发 text/html，就等于在同源站点上托管任意脚本。
var inlineableMediaTypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"image/webp":      true,
	"image/heic":      true,
	"video/mp4":       true,
	"video/quicktime": true,
	"video/webm":      true,
}

// safeServeContentType 决定媒体响应的 Content-Type。
// 返回 forceDownload=true 时调用方必须补 Content-Disposition: attachment，
// 让浏览器下载而非解释该响应体。
// 派生产物（.derived/、HLS）由服务端生成、类型已知，可直接给出。
func safeServeContentType(storedMIME, serveKey string) (contentType string, forceDownload bool) {
	switch path.Ext(serveKey) {
	case ".m3u8":
		// HLS 播放列表在部分系统上无默认 MIME 映射，显式补齐以便原生/hls.js 播放。
		return "application/vnd.apple.mpegurl", false
	case ".ts":
		return "video/mp2t", false
	}
	if strings.Contains(serveKey, ".derived/") {
		switch path.Ext(serveKey) {
		case ".webp":
			return "image/webp", false
		case ".jpg", ".jpeg":
			return "image/jpeg", false
		case ".mp4":
			return "video/mp4", false
		}
	}
	if inlineableMediaTypes[strings.ToLower(strings.TrimSpace(storedMIME))] {
		return storedMIME, false
	}
	return "application/octet-stream", true
}

// MediaBaseHandler 返回媒体基础 URL 信息：
//   - base_url：默认存储配置的 CDN 基础地址（对象 URL = base_url + "/" + objectKey），
//     未配置时返回空串，前端回退到后端 origin 的 /media/ 路径；
//   - nodes：所有已启用且配置了 CDN 域名的存储节点映射（configID → "https://cdn"），
//     供前端按资产实际所在存储节点精确生成链接（去重/混合存储场景下各节点 CDN 不同）。
type MediaBaseHandler struct {
	db     *gorm.DB
	router *storage.Router
}

func NewMediaBaseHandler(db *gorm.DB, router *storage.Router) *MediaBaseHandler {
	return &MediaBaseHandler{db: db, router: router}
}

func (h *MediaBaseHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		WriteAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "method not allowed")
		return
	}
	base := ""
	if h.router != nil {
		if config, err := h.router.DefaultConfig(r.Context()); err == nil && config.CDNDomain != "" {
			base = "https://" + strings.TrimRight(config.CDNDomain, "/")
		}
	}
	nodes := map[string]string{}
	if h.db != nil {
		var configs []model.StorageConfig
		if err := h.db.WithContext(r.Context()).
			Where("enabled = true AND cdn_domain <> ''").
			Find(&configs).Error; err == nil {
			for _, c := range configs {
				nodes[c.ID.String()] = "https://" + strings.TrimRight(c.CDNDomain, "/")
			}
		}
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"base_url": base, "nodes": nodes})
}
