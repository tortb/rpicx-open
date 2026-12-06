// Package urlban 实现 Spec 02 的 URL 封禁：管理员/自动审核可主动封禁某个访问路径
// （精确路径 / 单个 object key / 整个项目前缀），作为审核状态之外的第二道独立闸门。
//
// 多节点同步：写库的同时把生效封禁同步进 Redis（所有节点共享的那一层）——单条写
// ban:{pattern_hash}（供节点直接 O(1) 命中），并整体重建 ban:all 快照与递增 ban:version
// （供网关进程内缓存按版本失效，避免每请求查库）。解封同样清理这些 key，不能只删数据库。
package urlban

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

const (
	// cacheKeyVersion 封禁列表版本号：任何变更都会把它改成一个新值，
	// 网关据此判断进程内快照是否过期（也作为节点健康上报/主动拉取的轻量版本字段）。
	cacheKeyVersion = "ban:version"
	// cacheKeyAll 全量生效封禁快照（JSON 数组），节点与网关读一份即可完成前缀匹配。
	cacheKeyAll = "ban:all"
	// localTTL 进程内快照最长复用时间：即便版本号读取失败也不会长期用过时数据。
	localTTL = 10 * time.Second
)

var (
	ErrInvalidPatternType = errors.New("无效的封禁粒度")
	ErrEmptyPattern       = errors.New("封禁目标不能为空")
)

// Cache 是 urlban 需要的最小 Redis 能力（由 main 用 *redis.Client 适配注入）。
// 未注入（nil）时退化为「每次查库」，功能可用但无多节点缓存收益。
type Cache interface {
	// Get 缺失时返回 ("", nil)，不把 redis.Nil 当错误冒泡到业务层。
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
}

// Entry 是进入 Redis 快照的一条生效封禁（不含操作人等敏感/无用字段，节点只关心放不放行）。
type Entry struct {
	PatternType string     `json:"pattern_type"`
	Pattern     string     `json:"pattern"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// Match 命中结果，供 gatekeeper 决定拦截文案（封禁类型用于区分提示语）。
type Match struct {
	PatternType string
	Pattern     string
}

// Service URL 封禁业务服务。
type Service struct {
	db    *gorm.DB
	cache Cache
	now   func() time.Time

	mu       sync.Mutex
	snapshot []Entry
	version  string
	loadedAt time.Time
}

func NewService(db *gorm.DB, cache Cache) (*Service, error) {
	if db == nil {
		return nil, errors.New("urlban service db is required")
	}
	return &Service{db: db, cache: cache, now: time.Now}, nil
}

// ---- 匹配（gatekeeper 调用）-------------------------------------------------

// Check 判断给定访问路径是否命中生效中的封禁。path 为对象 key 或请求路径（已去首斜杠）。
// 命中 project_prefix 时按前缀匹配；exact_path/object_key 精确相等。
func (s *Service) Check(ctx context.Context, path string) (*Match, error) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	if path == "" {
		return nil, nil
	}
	entries, err := s.activeEntries(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		switch e.PatternType {
		case model.UrlBanProjectPrefix:
			if strings.HasPrefix(path, strings.TrimPrefix(e.Pattern, "/")) {
				return &Match{PatternType: e.PatternType, Pattern: e.Pattern}, nil
			}
		case model.UrlBanExactPath, model.UrlBanObjectKey:
			if strings.TrimPrefix(e.Pattern, "/") == path {
				return &Match{PatternType: e.PatternType, Pattern: e.Pattern}, nil
			}
		}
	}
	return nil, nil
}

// activeEntries 取生效封禁：优先读 Redis 快照（进程内缓存 + 版本失效），
// Redis 不可用或缺失时回退查库，保证单实例/无 Redis 环境下功能不缺失。
func (s *Service) activeEntries(ctx context.Context) ([]Entry, error) {
	if s.cache == nil {
		return s.loadFromDB(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.snapshot != nil && time.Since(s.loadedAt) < localTTL {
		version, err := s.cache.Get(ctx, cacheKeyVersion)
		if err == nil && version == s.version {
			return s.snapshot, nil
		}
	}
	raw, err := s.cache.Get(ctx, cacheKeyAll)
	if err == nil && raw != "" {
		var entries []Entry
		if jsonErr := json.Unmarshal([]byte(raw), &entries); jsonErr == nil {
			s.snapshot, s.version, s.loadedAt = filterExpired(entries, s.now()), s.readVersion(ctx), s.now()
			return s.snapshot, nil
		}
	}
	// Redis 无快照（首次启动/被清空）：查库兜底并顺带重建快照。
	entries, dbErr := s.loadFromDB(ctx)
	if dbErr != nil {
		return nil, dbErr
	}
	s.snapshot, s.version, s.loadedAt = entries, s.readVersion(ctx), s.now()
	return entries, nil
}

func (s *Service) readVersion(ctx context.Context) string {
	if v, err := s.cache.Get(ctx, cacheKeyVersion); err == nil {
		return v
	}
	return ""
}

func (s *Service) loadFromDB(ctx context.Context) ([]Entry, error) {
	var rows []model.UrlBan
	err := s.db.WithContext(ctx).
		Where("lifted_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", s.now()).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, Entry{PatternType: r.PatternType, Pattern: r.Pattern, ExpiresAt: r.ExpiresAt})
	}
	return entries, nil
}

func filterExpired(entries []Entry, now time.Time) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if e.ExpiresAt == nil || e.ExpiresAt.After(now) {
			out = append(out, e)
		}
	}
	return out
}

// ---- 管理（后台调用）--------------------------------------------------------

// CreateInput 新增封禁入参。
type CreateInput struct {
	PatternType string     `json:"pattern_type"`
	Pattern     string     `json:"pattern"`
	Reason      string     `json:"reason"`
	ExpiresAt   *time.Time `json:"expires_at"`
	// Source 留空即 manual_url（手动封禁），审核自动封禁传 auto_moderation。
	Source string `json:"source"`
	// AssetID 内容级封禁（审核/按资源封禁）关联的资源 ID。
	AssetID *uuid.UUID `json:"asset_id"`
	// ModerationInfo 审核类别与置信度摘要（JSON 文本），不含原图。
	ModerationInfo string `json:"moderation_info"`
}

// Create 新增一条封禁。同一 (粒度, 目标) 仍生效时视为更新原因/到期时间，
// 避免管理员连点造成唯一索引冲突报错。
func (s *Service) Create(ctx context.Context, in CreateInput, actor string) (*model.UrlBan, error) {
	pt := strings.TrimSpace(in.PatternType)
	if !model.ValidUrlBanPatternType(pt) {
		return nil, ErrInvalidPatternType
	}
	pattern := normalizePattern(pt, in.Pattern)
	if pattern == "" {
		return nil, ErrEmptyPattern
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(s.now()) {
		return nil, errors.New("到期时间必须晚于当前时间")
	}
	now := s.now()
	var out *model.UrlBan
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.UrlBan
		err := tx.Where("pattern_type = ? AND pattern = ? AND lifted_at IS NULL", pt, pattern).First(&existing).Error
		if err == nil {
			// 手动封禁优先（Spec 17-1）：同一目标已存在手动记录时，审核自动封禁
			// 不得改写原因与操作人——否则一条重复回调就能把管理员的处置记录抹平。
			if isAutoSource(in.Source) && isManualSource(existing.Source) {
				out = &existing
				return nil
			}
			updates := map[string]interface{}{
				"reason":     clamp(strings.TrimSpace(in.Reason), 255),
				"expires_at": in.ExpiresAt,
				"banned_by":  clamp(actor, 64),
				"banned_at":  now,
			}
			if uErr := tx.Model(&existing).Updates(updates).Error; uErr != nil {
				return uErr
			}
			existing.Reason = clamp(strings.TrimSpace(in.Reason), 255)
			existing.ExpiresAt = in.ExpiresAt
			existing.BannedBy = clamp(actor, 64)
			existing.BannedAt = now
			out = &existing
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		source := strings.TrimSpace(in.Source)
		if source == "" {
			source = model.UrlBanSourceManualURL
		}
		row := &model.UrlBan{
			ID: uuid.New(), PatternType: pt, Pattern: pattern,
			Reason: clamp(strings.TrimSpace(in.Reason), 255), BannedBy: clamp(actor, 64),
			BannedAt: now, ExpiresAt: in.ExpiresAt,
			Source: source, AssetID: in.AssetID,
			ModerationInfo: clamp(in.ModerationInfo, 2000),
		}
		if cErr := tx.Create(row).Error; cErr != nil {
			return cErr
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.syncCache(ctx)
	return out, nil
}

// Lift 解除封禁（软解除，保留历史）。必须同步清理 Redis，不能只删库。
// isAutoSource 判断封禁来源是否为审核/系统自动（空值按手动处理，兼容历史行）。
func isAutoSource(source string) bool {
	return strings.TrimSpace(source) == model.UrlBanSourceAutoModeration
}

func isManualSource(source string) bool {
	switch strings.TrimSpace(source) {
	case "", model.UrlBanSourceManualURL, model.UrlBanSourceManualContent, model.UrlBanSourceUserReport:
		return true
	}
	return false
}

func (s *Service) Lift(ctx context.Context, id uuid.UUID, actor string) (*model.UrlBan, error) {
	var row model.UrlBan
	if err := s.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("封禁记录不存在")
		}
		return nil, err
	}
	if row.LiftedAt == nil {
		now := s.now()
		if err := s.db.WithContext(ctx).Model(&row).Updates(map[string]interface{}{
			"lifted_at": now, "lifted_by": clamp(actor, 64),
		}).Error; err != nil {
			return nil, err
		}
		row.LiftedAt = &now
		row.LiftedBy = clamp(actor, 64)
	}
	// 清理该条对应的单条缓存 key，随后重建整体快照（含版本号变化）。
	if s.cache != nil {
		_ = s.cache.Del(ctx, patternKey(row.PatternType, row.Pattern))
	}
	s.syncCache(ctx)
	return &row, nil
}

// BanProjectPrefix 封禁某项目整个前缀（pattern = "<slug>/"）。
func (s *Service) BanProjectPrefix(ctx context.Context, projectID uuid.UUID, reason, actor string) (*model.UrlBan, error) {
	var item model.Project
	if err := s.db.WithContext(ctx).Select("slug").First(&item, "id = ?", projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("项目不存在")
		}
		return nil, err
	}
	return s.Create(ctx, CreateInput{PatternType: model.UrlBanProjectPrefix, Pattern: item.Slug + "/", Reason: reason}, actor)
}

// BanUserProjects 批量封禁某用户名下全部项目前缀（"一键封禁该用户所有内容"）。
// 返回实际新建/更新的封禁；无项目时返回空切片而非报错。
func (s *Service) BanUserProjects(ctx context.Context, userID uuid.UUID, reason, actor string) ([]model.UrlBan, error) {
	var slugs []string
	if err := s.db.WithContext(ctx).Model(&model.Project{}).
		Where("created_by = ?", userID).Pluck("slug", &slugs).Error; err != nil {
		return nil, err
	}
	out := make([]model.UrlBan, 0, len(slugs))
	for _, slug := range slugs {
		ban, err := s.Create(ctx, CreateInput{PatternType: model.UrlBanProjectPrefix, Pattern: slug + "/", Reason: reason}, actor)
		if err != nil {
			return out, err
		}
		out = append(out, *ban)
	}
	return out, nil
}

// ListQuery 管理后台列表筛选条件。
type ListQuery struct {
	PatternType string // 粒度筛选，空=全部
	Source      string // 来源筛选（auto_moderation / manual_url / ...），空=全部
	Status      string // active / lifted / expired，空=全部
	Pattern     string // 目标模糊匹配
	Start       time.Time
	End         time.Time
	Limit       int
	Offset      int
}

// List 分页查询封禁记录（含已解除，便于审计回溯）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]model.UrlBan, int64, error) {
	if q.Limit <= 0 {
		q.Limit = 20
	}
	now := s.now()
	db := s.db.WithContext(ctx).Model(&model.UrlBan{})
	if q.PatternType != "" {
		db = db.Where("pattern_type = ?", q.PatternType)
	}
	if q.Source != "" {
		db = db.Where("source = ?", q.Source)
	}
	if q.Pattern != "" {
		db = db.Where("pattern LIKE ?", "%"+q.Pattern+"%")
	}
	if !q.Start.IsZero() {
		db = db.Where("banned_at >= ?", q.Start)
	}
	if !q.End.IsZero() {
		db = db.Where("banned_at <= ?", q.End)
	}
	switch q.Status {
	case "active":
		db = db.Where("lifted_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", now)
	case "lifted":
		db = db.Where("lifted_at IS NOT NULL")
	case "expired":
		db = db.Where("lifted_at IS NULL AND expires_at IS NOT NULL AND expires_at <= ?", now)
	}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]model.UrlBan, 0)
	err := db.Order("banned_at DESC").Limit(q.Limit).Offset(q.Offset).Find(&items).Error
	return items, total, err
}

// ---- 缓存同步 ---------------------------------------------------------------

// syncCache 重建 Redis 快照并递增版本号。失败不阻断业务（下一次变更或本地 TTL 会兜底）。
func (s *Service) syncCache(ctx context.Context) {
	if s.cache == nil {
		s.mu.Lock()
		s.snapshot = nil
		s.loadedAt = time.Time{}
		s.mu.Unlock()
		return
	}
	entries, err := s.loadFromDB(ctx)
	if err != nil {
		return
	}
	payload, err := json.Marshal(entries)
	if err != nil {
		return
	}
	_ = s.cache.Set(ctx, cacheKeyAll, string(payload), 0)
	version := fmt.Sprintf("%d", s.now().UnixNano())
	_ = s.cache.Set(ctx, cacheKeyVersion, version, 0)
	// 单条 key 的 TTL 取到期时间：临时封禁到期后由 Redis 自动清理，无需额外清理任务。
	for _, e := range entries {
		ttl := time.Duration(0)
		if e.ExpiresAt != nil {
			ttl = e.ExpiresAt.Sub(s.now())
			if ttl <= 0 {
				continue
			}
		}
		_ = s.cache.Set(ctx, patternKey(e.PatternType, e.Pattern), "1", ttl)
	}
	s.mu.Lock()
	s.snapshot, s.version, s.loadedAt = entries, version, s.now()
	s.mu.Unlock()
}

// Snapshot 返回生效封禁快照与版本号，供内网节点主动拉取（Spec 02 二 的优化通道）。
func (s *Service) Snapshot(ctx context.Context) ([]Entry, string, error) {
	entries, err := s.loadFromDB(ctx)
	if err != nil {
		return nil, "", err
	}
	return entries, fmt.Sprintf("%d", s.now().UnixNano()), nil
}

// patternKey 单条封禁的 Redis key（Spec 02 建议的 ban:{pattern_hash}）。
func patternKey(patternType, pattern string) string {
	sum := sha256.Sum256([]byte(patternType + "\x00" + pattern))
	return "ban:" + hex.EncodeToString(sum[:])
}

// ---- 工具 -------------------------------------------------------------------

func normalizePattern(patternType, raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	switch patternType {
	case model.UrlBanProjectPrefix:
		// 前缀总以 "/" 结尾，保证 "slug" 与 "slug/" 行为一致，且不会误伤 "slug2/"。
		v = strings.TrimPrefix(v, "/")
		if !strings.HasSuffix(v, "/") {
			v += "/"
		}
		return clamp(v, 512)
	default:
		return clamp(strings.TrimPrefix(v, "/"), 512)
	}
}

func clamp(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
