// Package waf 边缘 WAF 的后端支撑：拦截记录落库、白名单管理、给边缘节点下发白名单快照。
//
// 引擎本身复用 OpenResty 生态的现成 WAF（见 deploy/openresty/waf/），本包不实现规则匹配——
// 自研规则引擎维护成本高且容易有疏漏，这里只负责「记录 + 白名单 + 分发」这三件必须由平台侧掌控的事。
// 拦截记录作为统一日志体系的第五类日志入库，共用保留期配置与归档清理，不另建一套日志存储。
package waf

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// maxBatchEvents 单次上报的条数上限：内部接口虽受 secret 保护，
// 但仍要防止异常客户端用一次请求灌爆日志表。
const maxBatchEvents = 200

// snapshotTTLSeconds 建议边缘缓存白名单的时长。太短会放大拉取压力，太长会让加白止血不及时。
const snapshotTTLSeconds = 30

// BlockEvent 边缘上报的单条拦截记录。
type BlockEvent struct {
	SourceIP   string    `json:"source_ip"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	Query      string    `json:"query"`
	Host       string    `json:"host"`
	RuleID     string    `json:"rule_id"`
	RuleGroup  string    `json:"rule_group"`
	Message    string    `json:"message"`
	MatchedArg string    `json:"matched_arg"`
	Action     string    `json:"action"`
	StatusCode int       `json:"status_code"`
	UserAgent  string    `json:"user_agent"`
	NodeName   string    `json:"node_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// IngestResult 上报处理结果（skipped 用于让边缘侧发现自己在发无效数据）。
type IngestResult struct {
	Accepted int `json:"accepted"`
	Skipped  int `json:"skipped"`
}

// Service WAF 后端服务。
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) (*Service, error) {
	if db == nil {
		return nil, errors.New("waf service db is required")
	}
	return &Service{db: db, now: time.Now}, nil
}

// Ingest 批量落库拦截记录。来源 IP 无法解析的行直接跳过：
// inet 列写入非法值会让整批插入失败，一条恶意记录不该拖垮同批的正常记录。
//
// SourceIP 由边缘上报，应当是**真实客户端 IP**：nginx 的 real_ip 模块按可信代理段
// 改写 $remote_addr（见 deploy/openresty/real-ip.conf），waf.lua 取的就是改写后的值，
// 而不是客户端可伪造的 X-Forwarded-For 首项。这里只做入库清洗，不重复解析。
func (s *Service) Ingest(ctx context.Context, events []BlockEvent) (*IngestResult, error) {
	if len(events) > maxBatchEvents {
		return nil, fmt.Errorf("单次最多上报 %d 条", maxBatchEvents)
	}
	now := s.now()
	rows := make([]model.WafBlockLog, 0, len(events))
	res := &IngestResult{}
	for _, ev := range events {
		ip := normalizeIP(ev.SourceIP)
		if ip == "" {
			res.Skipped++
			continue
		}
		action := strings.TrimSpace(ev.Action)
		if action != model.WafActionLogOnly {
			// 只承认 log_only 与 block 两种动作：其他值一律按 block 记账，
			// 否则边缘配置写错时会把"已拦截"记成"已放行"，误导误杀排查
			action = model.WafActionBlock
		}
		created := ev.CreatedAt
		if created.IsZero() {
			created = now
		}
		rows = append(rows, model.WafBlockLog{
			ID: uuid.New(), SourceIP: &ip,
			Method: clamp(ev.Method, 10),
			Path:   clamp(ev.Path, 512),
			// S-41：query 必须过与访问日志同一套脱敏，否则 SSE 的 access_token
			// 会明文进 waf_block_logs，并随归档外发到用户桶/备份。
			Query:      clamp(audit.SanitizeQuery(ev.Query), 1024),
			Host:       clamp(strings.ToLower(ev.Host), 255),
			RuleID:     clamp(ev.RuleID, 40),
			RuleGroup:  clamp(ev.RuleGroup, 40),
			Message:    clamp(ev.Message, 500),
			MatchedArg: clamp(fmt.Sprint(audit.Sanitize(ev.MatchedArg)), 500),
			Action:     clamp(action, 20),
			StatusCode: statusOrZero(ev.StatusCode),
			UserAgent:  clamp(ev.UserAgent, 255),
			NodeName:   clamp(ev.NodeName, 64),
			CreatedAt:  created,
		})
	}
	if len(rows) > 0 {
		if err := s.db.WithContext(ctx).CreateInBatches(&rows, 100).Error; err != nil {
			return nil, err
		}
		res.Accepted = len(rows)
	}
	return res, nil
}

// BlockQuery 拦截日志查询条件。时间窗由调用方给出（默认近 30 天，避免全表扫描）。
type BlockQuery struct {
	Start     time.Time
	End       time.Time
	SourceIP  string
	RuleID    string
	RuleGroup string
	Action    string
	Host      string
	NodeName  string
	Limit     int
	Offset    int
	Order     string
}

// ListBlocks 分页查询拦截记录。IP 过滤走 (source_ip, created_at) 复合索引。
func (s *Service) ListBlocks(ctx context.Context, q BlockQuery) ([]model.WafBlockLog, int64, error) {
	if q.Limit <= 0 {
		q.Limit = 20
	}
	if q.Order == "" {
		q.Order = "created_at desc"
	}
	db := s.db.WithContext(ctx).Model(&model.WafBlockLog{}).
		Where("created_at >= ? AND created_at <= ?", q.Start, q.End)
	if ip := normalizeIP(q.SourceIP); ip != "" {
		db = db.Where("source_ip = ?", ip)
	}
	if q.RuleID != "" {
		db = db.Where("rule_id = ?", q.RuleID)
	}
	if q.RuleGroup != "" {
		db = db.Where("rule_group = ?", q.RuleGroup)
	}
	if q.Action != "" {
		db = db.Where("action = ?", q.Action)
	}
	if q.Host != "" {
		db = db.Where("host = ?", strings.ToLower(q.Host))
	}
	if q.NodeName != "" {
		db = db.Where("node_name = ?", q.NodeName)
	}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := make([]model.WafBlockLog, 0)
	err := db.Order(q.Order).Limit(q.Limit).Offset(q.Offset).Find(&items).Error
	return items, total, err
}

// SnapshotEntry 边缘判定用的白名单条目。
type SnapshotEntry struct {
	IPCidr string `json:"ip_cidr"`
	RuleID string `json:"rule_id,omitempty"` // 空表示该来源全规则放行
}

// Snapshot 未过期白名单的快照，供边缘节点缓存后本地判定。
// 下发的是 CIDR 与规则 ID，不含任何用户身份或原因文本——边缘只需要知道"放不放行"。
func (s *Service) Snapshot(ctx context.Context) (map[string]interface{}, error) {
	entries, err := s.activeEntries(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"generated_at": s.now().UTC(),
		"ttl_seconds":  snapshotTTLSeconds,
		"entries":      entries,
	}, nil
}

// ---- 白名单管理 -------------------------------------------------------------

// AllowlistInput 新增/更新白名单。
type AllowlistInput struct {
	IPCidr    string     `json:"ip_cidr"`
	RuleID    string     `json:"rule_id"`
	Reason    string     `json:"reason"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// AddAllowlist 加白。同一 CIDR 重复提交视为更新（理由/到期/规则范围），
// 而不是报错——误杀现场管理员往往连点几次，报错只会拖慢止血。
func (s *Service) AddAllowlist(ctx context.Context, in AllowlistInput, actor string) (*model.WafAllowlist, error) {
	cidr, err := NormalizeCIDR(in.IPCidr)
	if err != nil {
		return nil, err
	}
	if cidr == "0.0.0.0/0" || cidr == "::/0" {
		return nil, errors.New("不允许把整段地址加白，这等于关闭 WAF")
	}
	if in.ExpiresAt != nil && in.ExpiresAt.Before(s.now()) {
		return nil, errors.New("到期时间必须晚于当前时间")
	}
	now := s.now()
	row := model.WafAllowlist{
		ID: uuid.New(), IPCidr: cidr, RuleID: clamp(strings.TrimSpace(in.RuleID), 40),
		Reason: clamp(strings.TrimSpace(in.Reason), 255), ExpiresAt: in.ExpiresAt,
		CreatedBy: clamp(actor, 64), CreatedAt: now, UpdatedAt: now,
	}
	err = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "ip_cidr"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"rule_id": row.RuleID, "reason": row.Reason, "expires_at": row.ExpiresAt,
			"created_by": row.CreatedBy, "updated_at": row.UpdatedAt,
		}),
	}).Create(&row).Error
	if err != nil {
		return nil, err
	}
	var out model.WafAllowlist
	if err := s.db.WithContext(ctx).Where("ip_cidr = ?", cidr).First(&out).Error; err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAllowlist 返回白名单；includeExpired=false 时过滤掉已到期项。
func (s *Service) ListAllowlist(ctx context.Context, includeExpired bool) ([]model.WafAllowlist, error) {
	items := make([]model.WafAllowlist, 0)
	db := s.db.WithContext(ctx).Order("created_at DESC")
	if !includeExpired {
		db = db.Where("expires_at IS NULL OR expires_at > ?", s.now())
	}
	err := db.Find(&items).Error
	return items, err
}

// DeleteAllowlist 撤销加白。
func (s *Service) DeleteAllowlist(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Delete(&model.WafAllowlist{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("白名单条目不存在")
	}
	return nil
}

func (s *Service) activeEntries(ctx context.Context) ([]SnapshotEntry, error) {
	rows, err := s.ListAllowlist(ctx, false)
	if err != nil {
		return nil, err
	}
	entries := make([]SnapshotEntry, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, SnapshotEntry{IPCidr: r.IPCidr, RuleID: r.RuleID})
	}
	return entries, nil
}

// ---- 工具 -----------------------------------------------------------------

// normalizeIP 委托统一模块（internal/security）：全仓库只有一处 IP 清洗实现，
// 避免这里和会话/审计各写一套导致同一个地址在库里长得不一样。
// 去掉 zone 与首尾空白，返回可写入 inet 的字符串；非法则空串。
func normalizeIP(raw string) string { return security.NormalizeIP(raw) }

// NormalizeCIDR 接受裸 IP 或 CIDR，统一规范化为 CIDR（裸 IP 补 /32 或 /128）。
// 实现同样收敛到 security.NormalizeCIDR，保留导出名是给管理端与既有调用点用。
func NormalizeCIDR(raw string) (string, error) { return security.NormalizeCIDR(raw) }

func statusOrZero(code int) int {
	if code < 100 || code > 599 {
		return 0
	}
	return code
}

func clamp(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
