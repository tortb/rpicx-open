package audit

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// HubConfig 控制异步日志管道。缓冲区满时丢弃新日志而不是阻塞业务请求。
type HubConfig struct {
	BufferSize    int
	BatchSize     int
	FlushInterval time.Duration
}

func DefaultHubConfig() HubConfig {
	return HubConfig{BufferSize: 8192, BatchSize: 200, FlushInterval: time.Second}
}

type HubStats struct {
	Written int64
	Dropped int64
	Failed  int64
	Queued  int64
}

// Hub 是四类日志与总审计表的统一异步写入入口：请求路径只做一次非阻塞入队，
// 由后台 goroutine 批量落库，进程退出时 Flush 残留。
// RoleResolver 解析操作者角色：管理员在后台的动作必须落 admin_access_logs，
// 不能混进用户自己可见的操作历史。
type RoleResolver func(ctx context.Context, userID uuid.UUID) (string, error)

type Hub struct {
	db        *gorm.DB
	cfg       HubConfig
	ch        chan interface{}
	sinks     []Sink
	roles     RoleResolver
	roleCache map[string]string
	closed    atomic.Bool
	wg        sync.WaitGroup
	written   atomic.Int64
	dropped   atomic.Int64
	failed    atomic.Int64
}

func NewHub(db *gorm.DB, cfg HubConfig) *Hub {
	if cfg.BufferSize <= 0 || cfg.BatchSize <= 0 || cfg.FlushInterval <= 0 {
		cfg = DefaultHubConfig()
	}
	h := &Hub{db: db, cfg: cfg, ch: make(chan interface{}, cfg.BufferSize), roleCache: map[string]string{}}
	h.wg.Add(1)
	go h.run()
	return h
}

// UseSink 注册日志分流目标（如后续独立日志服务器）。仅应在启动阶段调用。
func (h *Hub) UseSink(s Sink) {
	if h == nil || s == nil {
		return
	}
	h.sinks = append(h.sinks, s)
}

// UseRoleResolver 注入角色解析器（仅应在启动阶段调用）。未注入时只按动作前缀判定。
func (h *Hub) UseRoleResolver(r RoleResolver) { h.roles = r }

// lookupRole 在写日志的后台 goroutine 里解析角色，请求路径不承担这次查询。
// 返回值：角色名（解析不出时为空串）与「是否管理员」。
// 解析结果按 actorID 缓存，避免一次批量落库对同一管理员重复查库。
func (h *Hub) lookupRole(ctx context.Context, actorID *uuid.UUID) (string, bool) {
	if h.roles == nil || actorID == nil {
		return "", false
	}
	key := actorID.String()
	if cached, ok := h.roleCache[key]; ok {
		return cached, cached == "admin" || cached == "super_admin"
	}
	role, err := h.roles(ctx, *actorID)
	if err != nil {
		return "", false
	}
	if h.roleCache == nil {
		h.roleCache = map[string]string{}
	}
	if len(h.roleCache) < 4096 {
		h.roleCache[key] = role
	}
	return role, role == "admin" || role == "super_admin"
}

// Submit 非阻塞入队，返回是否成功；绝不等待落库。
func (h *Hub) Submit(row interface{}) bool {
	if h == nil || h.closed.Load() {
		return false
	}
	select {
	case h.ch <- row:
		return true
	default:
		h.dropped.Add(1)
		return false
	}
}

func (h *Hub) Stats() HubStats {
	if h == nil {
		return HubStats{}
	}
	return HubStats{Written: h.written.Load(), Dropped: h.dropped.Load(), Failed: h.failed.Load(), Queued: int64(len(h.ch))}
}

func (h *Hub) run() {
	defer h.wg.Done()
	ticker := time.NewTicker(h.cfg.FlushInterval)
	defer ticker.Stop()
	b := &logBatch{}
	for {
		select {
		case row, ok := <-h.ch:
			if !ok {
				h.write(b)
				return
			}
			b.add(row)
			if b.count >= h.cfg.BatchSize {
				h.write(b)
				b = &logBatch{}
			}
		case <-ticker.C:
			// 低流量时也必须按时落库，否则日志会长期滞留在缓冲区
			if b.count > 0 {
				h.write(b)
				b = &logBatch{}
			}
		}
	}
}

// Close 停止接收并写尽缓冲区。
func (h *Hub) Close() {
	if h == nil {
		return
	}
	if h.closed.CompareAndSwap(false, true) {
		close(h.ch)
	}
	h.wg.Wait()
}

// Shutdown 带截止时间的关闭：超时则把仍在排队的条目计入 dropped。
func (h *Hub) Shutdown(ctx context.Context) error {
	if h == nil {
		return nil
	}
	if h.closed.CompareAndSwap(false, true) {
		close(h.ch)
	}
	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		h.dropped.Add(int64(len(h.ch)))
		return ctx.Err()
	}
}

func (h *Hub) write(b *logBatch) {
	if h == nil || b == nil || b.count == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// 总账在此展开成分表镜像：角色查询留在后台，不占用请求路径
	for _, auditRow := range append([]*model.AuditLog(nil), b.audit...) {
		role, isAdmin := h.lookupRole(ctx, auditRow.ActorID)
		// Spec 17-12：操作者角色是审计必填字段。业务 handler 沿用旧签名写不进角色，
		// 在这里按 actorID 补齐；解析失败留空即可，不能因为一次查询失败丢掉整条审计。
		if auditRow.ActorRole == "" {
			auditRow.ActorRole = clampLen(role, 50)
		}
		for _, mirrored := range mirrorRows(auditRow, isAdmin) {
			b.add(mirrored)
		}
	}
	for _, group := range b.groups() {
		if group.n == 0 {
			continue
		}
		// S-38：审计日志是取证数据，单次瞬时故障（连接抖动、死锁、主从切换）
		// 不能让一整批直接消失 —— 先做有限次退避重试，重试耗尽才计数并告警。
		if err := h.insertWithRetry(ctx, group.rows); err != nil {
			h.failed.Add(int64(group.n))
			log.Printf("audit hub: insert %s failed after retries (%d rows dropped): %s", group.table, group.n, preview(err))
			continue
		}
		h.written.Add(int64(group.n))
	}
	h.fanOut(b)
}

// auditInsertAttempts 是单个分表的落库尝试次数（含首次）。
const auditInsertAttempts = 3

// insertWithRetry 对整批做有限次退避重试，尊重传入 ctx 的截止时间。
func (h *Hub) insertWithRetry(ctx context.Context, rows interface{}) error {
	var err error
	backoff := 50 * time.Millisecond
	for attempt := 1; attempt <= auditInsertAttempts; attempt++ {
		if err = h.db.WithContext(ctx).CreateInBatches(rows, 100).Error; err == nil {
			return nil
		}
		if attempt == auditInsertAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(backoff):
		}
		backoff *= 4
	}
	return err
}

// fanOut 把同一批日志推给扩展 Sink（外部日志服务器等）；失败只记录，不影响入库结果。
func (h *Hub) fanOut(b *logBatch) {
	if len(h.sinks) == 0 {
		return
	}
	rows := b.sunkRows()
	if len(rows) == 0 {
		return
	}
	for _, s := range h.sinks {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.Write(ctx, rows); err != nil {
			h.failed.Add(1)
			log.Printf("audit hub: sink %s failed: %s", s.Name(), preview(err))
		}
		cancel()
	}
}

type rowGroup struct {
	table string
	rows  interface{}
	n     int
}

type logBatch struct {
	audit       []*model.AuditLog
	userAction  []*model.UserActionLog
	violation   []*model.ViolationLog
	adminAccess []*model.AdminAccessLog
	apiAccess   []*model.ApiAccessLog
	count       int
}

func (b *logBatch) add(row interface{}) {
	switch r := row.(type) {
	case *model.AuditLog:
		b.audit = append(b.audit, r)
	case *model.UserActionLog:
		b.userAction = append(b.userAction, r)
	case *model.ViolationLog:
		b.violation = append(b.violation, r)
	case *model.AdminAccessLog:
		b.adminAccess = append(b.adminAccess, r)
	case *model.ApiAccessLog:
		b.apiAccess = append(b.apiAccess, r)
	default:
		return
	}
	b.count++
}

func (b *logBatch) groups() []rowGroup {
	return []rowGroup{
		{"audit_logs", b.audit, len(b.audit)},
		{"user_action_logs", b.userAction, len(b.userAction)},
		{"violation_logs", b.violation, len(b.violation)},
		{"admin_access_logs", b.adminAccess, len(b.adminAccess)},
		{"api_access_logs", b.apiAccess, len(b.apiAccess)},
	}
}

// sunkRows 展平成带表名的条目，供外部 Sink（独立日志服务器）消费。
func (b *logBatch) sunkRows() []SunkRow {
	var out []SunkRow
	for _, group := range b.groups() {
		switch rows := group.rows.(type) {
		case []*model.AuditLog:
			for _, r := range rows {
				out = append(out, SunkRow{Table: group.table, Row: r})
			}
		case []*model.UserActionLog:
			for _, r := range rows {
				out = append(out, SunkRow{Table: group.table, Row: r})
			}
		case []*model.ViolationLog:
			for _, r := range rows {
				out = append(out, SunkRow{Table: group.table, Row: r})
			}
		case []*model.AdminAccessLog:
			for _, r := range rows {
				out = append(out, SunkRow{Table: group.table, Row: r})
			}
		case []*model.ApiAccessLog:
			for _, r := range rows {
				out = append(out, SunkRow{Table: group.table, Row: r})
			}
		}
	}
	return out
}

func nullIP(raw string) *string {
	if raw == "" || raw == "0.0.0.0" {
		return nil
	}
	v := raw
	return &v
}

func ptrUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	v := id
	return &v
}
