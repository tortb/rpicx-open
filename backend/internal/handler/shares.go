package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/urlban"
)

// ShareHandler manages public share links. A share targets either a single
// asset or an album (snapshot via share_items). Creating and revoking shares
// requires authentication; resolving a share and streaming its media are
// public. Password-protected shares keep content hidden until the correct
// password is supplied via POST /api/v1/shares/{token}/verify. The media
// stream is authorized by a short-lived HMAC signature embedded in the URL so
// <img>/<video> tags work without cookies or custom headers.
type ShareHandler struct {
	db              *gorm.DB
	resolver        StorageResolver
	signingSecret   []byte
	mediaTokenTTL   time.Duration
	now             func() time.Time
	audit           *audit.Logger
	frontendBaseURL string
	// banCheck 命中 URL 封禁（Spec 02 一），优先级高于审核状态；未注入则跳过该闸门。
	banCheck func(ctx context.Context, path string) (*urlban.Match, error)
}

// SetBanChecker 注入 URL 封禁检查器（由 main 接线 urlban.Service.Check）。
func (h *ShareHandler) SetBanChecker(fn func(ctx context.Context, path string) (*urlban.Match, error)) {
	h.banCheck = fn
}

// urlBanned 命中 URL 封禁：既检查底层对象 key，也检查分享链接本身的路径
// （exact_path 场景：管理员封禁 "/s/xxx" 这条被举报的分享链接）。objectKey 可为空。
func (h *ShareHandler) urlBanned(ctx context.Context, token, objectKey string) (*urlban.Match, error) {
	if h.banCheck == nil {
		return nil, nil
	}
	if m, err := h.banCheck(ctx, "s/"+token); err != nil || m != nil {
		return m, err
	}
	if objectKey == "" {
		return nil, nil
	}
	return h.banCheck(ctx, objectKey)
}

func NewShareHandler(db *gorm.DB, resolver StorageResolver, signingSecret []byte) (*ShareHandler, error) {
	if db == nil || resolver == nil || len(signingSecret) == 0 {
		return nil, errors.New("share handler dependencies are required")
	}
	return &ShareHandler{db: db, resolver: resolver, signingSecret: signingSecret, mediaTokenTTL: 24 * time.Hour, now: time.Now}, nil
}

// SetFrontendBaseURL 设置前端站点地址（如 https://example.com），用于生成完整分享链接。
func (h *ShareHandler) SetFrontendBaseURL(base string) {
	h.frontendBaseURL = strings.TrimRight(base, "/")
}

// shareURL 生成完整的分享页面地址；未配置前端地址时返回相对路径 /s/{token}。
func (h *ShareHandler) shareURL(token string) string {
	if h.frontendBaseURL != "" {
		return h.frontendBaseURL + "/s/" + token
	}
	return "/s/" + token
}

func (h *ShareHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

func newShareToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Create makes a share link for one of the caller's assets (asset_id) or an
// album (album_id, mutually exclusive). Optional password protects the link;
// optional expires_in limits its lifetime (e.g. "7d").
func (h *ShareHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var input struct {
		AssetID   string `json:"asset_id"`
		AlbumID   string `json:"album_id"`
		Password  string `json:"password"`
		ExpiresIn string `json:"expires_in"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	assetID, hasAsset := parseOptionalUUID(input.AssetID)
	albumID, hasAlbum := parseOptionalUUID(input.AlbumID)
	if hasAsset == hasAlbum {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "asset_id 与 album_id 必须且只能提供一个")
		return
	}

	share := model.Share{Token: "", CreatedBy: userID}
	if password := strings.TrimSpace(input.Password); password != "" {
		hash, hashErr := security.HashPassword(password)
		if hashErr != nil {
			WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to hash password")
			return
		}
		share.PasswordHash = hash
	}
	if expiresIn := strings.TrimSpace(input.ExpiresIn); expiresIn != "" {
		duration, dErr := parseShareExpiry(expiresIn)
		if dErr != nil {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid expires_in")
			return
		}
		expiresAt := h.now().Add(duration)
		share.ExpiresAt = &expiresAt
	}

	ctx := r.Context()
	if hasAlbum {
		var album model.Album
		if err := h.db.WithContext(ctx).Where("id = ?", albumID).First(&album).Error; err != nil {
			WriteAPIError(w, http.StatusNotFound, CodeNotFound, "album not found")
			return
		}
		if err := middleware.EnsureOwner(userID, album.UserID); err != nil {
			WriteAPIError(w, http.StatusForbidden, CodeForbidden, "forbidden")
			return
		}
		// 相册模式：不允许分享空相册（无可分享内容）
		var links []model.AlbumAsset
		if err := h.db.WithContext(ctx).Where("album_id = ?", albumID).Order("sort_order").Find(&links).Error; err != nil {
			WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load album assets")
			return
		}
		if len(links) == 0 {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "相册为空，请先添加资产再分享")
			return
		}
		token, err := newShareToken()
		if err != nil {
			WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to create share")
			return
		}
		share.Token = token
		share.AlbumID = &albumID
		err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&share).Error; err != nil {
				return err
			}
			items := make([]model.ShareItem, 0, len(links))
			for i, link := range links {
				items = append(items, model.ShareItem{ShareID: share.ID, AssetID: link.AssetID, SortOrder: i})
			}
			return tx.Create(&items).Error
		})
		if err != nil {
			WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to create share")
			return
		}
		if h.audit != nil {
			_ = h.audit.Log(ctx, audit.Entry{
				ActorID:    &userID,
				Action:     audit.ActionAlbumShare,
				Resource:   "album",
				ResourceID: &albumID,
				IPAddress:  clientIP(r),
				UserAgent:  r.UserAgent(),
				Metadata:   map[string]string{"token": share.Token},
			})
		}
		WriteAPIResponse(w, http.StatusCreated, CodeOK, "ok", shareResponse(&share, "album", nil, h.shareURL(share.Token)))
		return
	}

	// 单资产模式
	var asset model.Asset
	if err := h.db.WithContext(ctx).Where("id = ?", assetID).First(&asset).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "asset not found")
		return
	}
	if err := middleware.EnsureOwner(userID, asset.UserID); err != nil {
		WriteAPIError(w, http.StatusForbidden, CodeForbidden, "forbidden")
		return
	}
	if asset.DeletedAt.Valid {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "asset is in trash")
		return
	}
	token, err := newShareToken()
	if err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to create share")
		return
	}
	share.Token = token
	share.AssetID = &assetID
	if err := h.db.WithContext(ctx).Create(&share).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to create share")
		return
	}
	if h.audit != nil {
		_ = h.audit.Log(ctx, audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionAssetShare,
			Resource:   "asset",
			ResourceID: &assetID,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
			Metadata:   map[string]string{"token": share.Token},
		})
	}
	WriteAPIResponse(w, http.StatusCreated, CodeOK, "ok", shareResponse(&share, "asset", []map[string]interface{}{publicAsset(&asset)}, h.shareURL(share.Token)))
}

// List returns the caller's share links (most recent first) for the shared
// management page.
func (h *ShareHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var shares []model.Share
	if err := h.db.WithContext(r.Context()).Where("created_by = ?", userID).Order("created_at DESC").Limit(100).Find(&shares).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to load shares")
		return
	}
	type item struct {
		Share            map[string]interface{}   `json:"share"`
		Kind             string                   `json:"kind"`
		Asset            *model.Asset             `json:"asset"`
		AlbumName        string                   `json:"album_name,omitempty"`
		ItemCount        int                      `json:"item_count"`
		Thumbnails       []map[string]interface{} `json:"thumbnails"`
		RequiresPassword bool                     `json:"requires_password"`
		URL              string                   `json:"url"`
	}
	items := make([]item, 0, len(shares))
	for i := range shares {
		share := &shares[i]
		assets, err := h.loadShareAssets(r.Context(), share)
		if err != nil {
			continue
		}
		kind := shareKind(share)
		thumbnails := make([]map[string]interface{}, 0, min(len(assets), 3))
		for _, a := range assets {
			if a.MediaType == "image" {
				thumbnails = append(thumbnails, publicAsset(&a))
				if len(thumbnails) >= 3 {
					break
				}
			}
		}
		albumName := ""
		if share.AlbumID != nil {
			var album model.Album
			if err := h.db.WithContext(r.Context()).Select("name").Where("id = ?", share.AlbumID).First(&album).Error; err == nil {
				albumName = album.Name
			}
		}
		items = append(items, item{
			Share: map[string]interface{}{
				"id": share.ID, "token": share.Token, "asset_id": share.AssetID,
				"album_id": share.AlbumID, "expires_at": share.ExpiresAt, "created_at": share.CreatedAt,
			},
			Kind:             kind,
			Asset:            firstAssetPtr(assets),
			AlbumName:        albumName,
			ItemCount:        len(assets),
			Thumbnails:       thumbnails,
			RequiresPassword: share.PasswordHash != "",
			URL:              h.shareURL(share.Token),
		})
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"items": items})
}

// Revoke deletes one of the caller's share links.
func (h *ShareHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	idText := strings.TrimPrefix(r.URL.Path, "/api/v1/shares/")
	idText = strings.TrimSuffix(idText, "/")
	shareID, err := uuid.Parse(idText)
	if err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid share id")
		return
	}
	var share model.Share
	if err := h.db.WithContext(r.Context()).Where("id = ?", shareID).First(&share).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "share not found")
		return
	}
	if err := middleware.EnsureOwner(userID, share.CreatedBy); err != nil {
		WriteAPIError(w, http.StatusForbidden, CodeForbidden, "forbidden")
		return
	}
	if err := h.db.WithContext(r.Context()).Delete(&share).Error; err != nil {
		WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "failed to revoke share")
		return
	}
	if h.audit != nil {
		_ = h.audit.Log(r.Context(), audit.Entry{
			ActorID:    &userID,
			Action:     audit.ActionShareRevoke,
			Resource:   "share",
			ResourceID: &share.ID,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
		})
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]interface{}{"revoked": true})
}

// GetPublic resolves a share by token. Password-protected shares expose only
// metadata until the password is verified.
func (h *ShareHandler) GetPublic(w http.ResponseWriter, r *http.Request) {
	share, assets, ok := h.resolvePublic(w, r)
	if !ok {
		return
	}
	if share.PasswordHash != "" {
		WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", shareResponse(share, shareKind(share), nil, h.shareURL(share.Token)))
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", h.publicItemsResponse(share, assets, r))
}

// Verify checks the password for a protected share and, on success, returns
// the assets plus signed media URLs.
func (h *ShareHandler) Verify(w http.ResponseWriter, r *http.Request) {
	share, assets, ok := h.resolvePublic(w, r)
	if !ok {
		return
	}
	if share.PasswordHash == "" {
		WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", h.publicItemsResponse(share, assets, r))
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	valid, err := security.VerifyPassword(share.PasswordHash, input.Password)
	if err != nil || !valid {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "密码错误")
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", h.publicItemsResponse(share, assets, r))
}

// publicItemsResponse 组装公开响应：kind + items[]（每项含资产与签名媒体 URL）。
func (h *ShareHandler) publicItemsResponse(share *model.Share, assets []model.Asset, r *http.Request) map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(assets))
	for i := range assets {
		a := &assets[i]
		item := publicAsset(a)
		item["media_url"] = h.mediaURL(share.Token, a.ID, a.ObjectKey)
		items = append(items, item)
	}
	return shareResponse(share, shareKind(share), items, h.shareURL(share.Token))
}

// ServeMedia streams the shared asset identified by ?asset=<uuid> (required for
// album shares; single-asset shares fall back to their own asset). Authorization
// is a short-lived HMAC signature (expire + sig) issued with the share info.
func (h *ShareHandler) ServeMedia(w http.ResponseWriter, r *http.Request) {
	tokens := r.PathValue("token")
	var token string
	if tokens != "" {
		token = tokens
	} else {
		token = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/shares/"), "/media")
	}
	var share model.Share
	if err := h.db.WithContext(r.Context()).Where("token = ?", token).First(&share).Error; err != nil {
		http.NotFound(w, r)
		return
	}
	if share.ExpiresAt != nil && h.now().After(*share.ExpiresAt) {
		http.NotFound(w, r)
		return
	}
	assetID, err := h.resolveMediaAsset(r.Context(), &share, r.URL.Query().Get("asset"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var asset model.Asset
	if err := h.db.WithContext(r.Context()).Where("id = ?", assetID).First(&asset).Error; err != nil {
		http.NotFound(w, r)
		return
	}
	// URL 封禁闸门（优先级高于审核状态）：命中即拦，即使该对象审核已通过。
	match, banErr := h.urlBanned(r.Context(), token, asset.ObjectKey)
	if banErr != nil {
		// B5 修复：封禁判定故障时 fail-closed，见 media.go 同款说明。
		http.Error(w, "ban check unavailable", http.StatusServiceUnavailable)
		return
	}
	if match != nil {
		WriteBlockedPage(w, BlockedContentBanned)
		return
	}
	// 违规内容禁止访问：必须与 /media/{key}、/api/v1/media/{id} 同口径，
	// 按 object_key 判定（SHA256 去重下同一物理文件的多条资产记录，任一违规即整体拦截）。
	if approved, err := objectKeyApproved(r.Context(), h.db, asset.ObjectKey); err != nil || !approved {
		http.NotFound(w, r)
		return
	}
	expireRaw, sig := r.URL.Query().Get("expire"), r.URL.Query().Get("sig")
	if expireRaw == "" || sig == "" {
		http.NotFound(w, r)
		return
	}
	expire, err := strconv.ParseInt(expireRaw, 10, 64)
	if err != nil || h.now().Unix() >= expire {
		http.NotFound(w, r)
		return
	}
	if !h.verifyMediaSignature(token, assetID, asset.ObjectKey, expire, sig) {
		http.NotFound(w, r)
		return
	}
	engine, err := h.resolver.Engine(r.Context(), asset.StorageConfigID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	reader, err := engine.Download(r.Context(), asset.ObjectKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer reader.Close()
	// B1 修复：分享直出同样只信任入库 MIME，不按对象 key 后缀推导 Content-Type。
	contentType, forceDownload := safeServeContentType(asset.MIMEType, asset.ObjectKey)
	w.Header().Set("Content-Type", contentType)
	if forceDownload {
		w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(asset.ObjectKey)+`"`)
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	// 优先使用 http.ServeContent 以支持 Range 请求（视频拖拽进度条），
	// 要求 reader 实现 io.ReadSeeker（本地存储返回 *os.File 满足此条件）。
	if seeker, ok := reader.(io.ReadSeeker); ok {
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, path.Base(asset.ObjectKey), asset.CreatedAt, seeker)
		return
	}
	_, _ = io.Copy(w, reader)
}

// resolveMediaAsset 定位媒体目标资产：album 模式必须带 asset 参数且属于快照；
// asset 模式无参数时回退分享自身的资产。
func (h *ShareHandler) resolveMediaAsset(ctx context.Context, share *model.Share, assetParam string) (uuid.UUID, error) {
	if share.AssetID != nil && assetParam == "" {
		return *share.AssetID, nil
	}
	assetID, err := uuid.Parse(assetParam)
	if err != nil {
		return uuid.Nil, errors.New("invalid asset")
	}
	if share.AssetID != nil && assetID == *share.AssetID {
		return assetID, nil
	}
	if share.AlbumID != nil {
		var count int64
		err := h.db.WithContext(ctx).Model(&model.ShareItem{}).
			Where("share_id = ? AND asset_id = ?", share.ID, assetID).Count(&count).Error
		if err == nil && count > 0 {
			return assetID, nil
		}
	}
	return uuid.Nil, errors.New("asset not in share")
}

func (h *ShareHandler) resolvePublic(w http.ResponseWriter, r *http.Request) (*model.Share, []model.Asset, bool) {
	tokens := r.PathValue("token")
	var token string
	if tokens != "" {
		token = tokens
	} else {
		token = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/shares/"), "/media")
	}
	var share model.Share
	if err := h.db.WithContext(r.Context()).Where("token = ?", token).First(&share).Error; err != nil {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "share not found")
		return nil, nil, false
	}
	if share.ExpiresAt != nil && h.now().After(*share.ExpiresAt) {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "分享已过期")
		return nil, nil, false
	}
	// URL 封禁闸门：被举报的分享链接即便内容审核通过也应拦截。
	banned, banErr := h.urlBanned(r.Context(), token, "")
	if banErr != nil {
		// B5 修复：封禁判定故障时 fail-closed，不给被举报的分享链接留出口。
		http.Error(w, "ban check unavailable", http.StatusServiceUnavailable)
		return nil, nil, false
	}
	if banned != nil {
		WriteAPIError(w, http.StatusForbidden, CodeForbidden, "该内容已被限制访问")
		return nil, nil, false
	}
	assets, err := h.loadShareAssets(r.Context(), &share)
	if err != nil || len(assets) == 0 {
		WriteAPIError(w, http.StatusNotFound, CodeNotFound, "内容不存在或已删除")
		return nil, nil, false
	}
	return &share, assets, true
}

// loadShareAssets 加载分享资产：资产模式=[原资产]；相册模式=快照（按 sort_order）。
func (h *ShareHandler) loadShareAssets(ctx context.Context, share *model.Share) ([]model.Asset, error) {
	if share.AssetID != nil {
		var asset model.Asset
		if err := h.db.WithContext(ctx).Where("id = ?", share.AssetID).First(&asset).Error; err != nil {
			return nil, err
		}
		if asset.DeletedAt.Valid {
			return nil, errors.New("asset in trash")
		}
		if approved, err := objectKeyApproved(ctx, h.db, asset.ObjectKey); err != nil || !approved {
			return nil, errors.New("asset blocked")
		}
		return []model.Asset{asset}, nil
	}
	if share.AlbumID != nil {
		var assets []model.Asset
		err := h.db.WithContext(ctx).
			Joins("JOIN share_items si ON si.asset_id = assets.id").
			Where("si.share_id = ?", share.ID).
			Order("si.sort_order").
			Find(&assets).Error
		if err != nil {
			return nil, err
		}
		// 过滤回收站，再按 object_key 统一判定审核状态（同物理文件下全部资产须 approved）
		candidates := make([]model.Asset, 0, len(assets))
		keys := make([]string, 0, len(assets))
		for _, a := range assets {
			if a.DeletedAt.Valid {
				continue
			}
			candidates = append(candidates, a)
			keys = append(keys, a.ObjectKey)
		}
		approved, err := objectKeysApproved(ctx, h.db, keys)
		if err != nil {
			return nil, err
		}
		out := make([]model.Asset, 0, len(candidates))
		for _, a := range candidates {
			if approved[a.ObjectKey] {
				out = append(out, a)
			}
		}
		return out, nil
	}
	return nil, errors.New("share has no target")
}

// mediaSignature derives an HMAC-SHA256 signature over the share token, the
// asset id + object key and an expiry timestamp.
func (h *ShareHandler) mediaSignature(token string, assetID uuid.UUID, objectKey string, expire int64) string {
	mac := hmac.New(sha256.New, h.signingSecret)
	_, _ = mac.Write([]byte(token + ":" + assetID.String() + ":" + objectKey + ":" + strconv.FormatInt(expire, 10)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (h *ShareHandler) verifyMediaSignature(token string, assetID uuid.UUID, objectKey string, expire int64, sig string) bool {
	expected := h.mediaSignature(token, assetID, objectKey, expire)
	return hmac.Equal([]byte(expected), []byte(sig))
}

// mediaURL issues a signed, time-boxed media URL for use in <img>/<video>.
func (h *ShareHandler) mediaURL(token string, assetID uuid.UUID, objectKey string) string {
	expire := h.now().Add(h.mediaTokenTTL).Unix()
	return "/api/v1/shares/" + token + "/media?expire=" + strconv.FormatInt(expire, 10) + "&asset=" + assetID.String() + "&sig=" + h.mediaSignature(token, assetID, objectKey, expire)
}

func shareKind(share *model.Share) string {
	if share.AlbumID != nil {
		return "album"
	}
	return "asset"
}

// shareResponse 组装分享元数据（items 为空则仅元数据——密码保护场景）。
func shareResponse(share *model.Share, kind string, items []map[string]interface{}, shareURL string) map[string]interface{} {
	resp := map[string]interface{}{
		"token":             share.Token,
		"kind":              kind,
		"requires_password": share.PasswordHash != "",
		"created_at":        share.CreatedAt.Format(time.RFC3339),
		"items":             items,
	}
	if shareURL != "" {
		resp["share_url"] = shareURL
	}
	if share.ExpiresAt != nil {
		resp["expires_at"] = share.ExpiresAt.Format(time.RFC3339)
	}
	// 兼容：单资产分享保留顶层 asset/media_url 字段
	if kind == "asset" && len(items) > 0 {
		resp["asset"] = items[0]
		if url, ok := items[0]["media_url"].(string); ok {
			resp["media_url"] = url
		}
	}
	return resp
}

func publicAsset(a *model.Asset) map[string]interface{} {
	shotAt := ""
	if a.ShotAt != nil {
		shotAt = a.ShotAt.Format(time.RFC3339)
	}
	return map[string]interface{}{
		"id":            a.ID,
		"media_type":    a.MediaType,
		"mime_type":     a.MIMEType,
		"original_name": a.OriginalName,
		"size_bytes":    a.SizeBytes,
		"status":        a.Status,
		"shot_at":       shotAt,
	}
}

func firstAssetPtr(assets []model.Asset) *model.Asset {
	if len(assets) == 0 {
		return nil
	}
	return &assets[0]
}

func parseOptionalUUID(raw string) (uuid.UUID, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func parseShareExpiry(value string) (time.Duration, error) {
	// 上限 30 天：防止构造近乎永久的分享链接（签名泄露后无法自然失效）
	const maxShareExpiry = 30 * 24 * time.Hour
	var duration time.Duration
	if strings.HasSuffix(value, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(value, "d"))
		if err != nil || days <= 0 {
			return 0, errors.New("invalid day count")
		}
		duration = time.Duration(days) * 24 * time.Hour
	} else {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			return 0, errors.New("invalid duration")
		}
		duration = parsed
	}
	if duration > maxShareExpiry {
		return 0, errors.New("expiry exceeds 30 days")
	}
	return duration, nil
}
