package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/logexport"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// Spec 17-2 异步导出：数据量超过同步上限时改由任务台账承接。
//
// 三条不可让的口径写在这里，避免下一位改代码的人以为可以放宽：
//  1. 任务只存「怎么导」不存「导出的数据」——执行时按台账里的条件重新查询，
//     条件解析与同步导出共用 parseExportSpec，两条路径不会给出不同的行集。
//  2. 产物落在 EXPORT_DIR（默认 data/exports），目录不在任何静态路由下；
//     下载必须走带鉴权的接口，链接本身不含令牌（Bearer 链接会出现在代理日志里）。
//  3. 明文（plain）任务只有 super_admin 能创建，创建与下载各自留审计。
const (
	// logExportTaskTTL 产物文件与下载窗口的存活时间。台账行不删，只删文件。
	// 定 24 小时而不是更长：导出文件是个人信息的集合，落盘后每多留一小时，
	// 被读到或被备份带走的面就多一小时。
	logExportTaskTTL = 24 * time.Hour
	// logExportAsyncMaxRows 单个异步任务的行数硬上限。超过仍然拒绝（不静默截断），
	// 因为「被截断的导出」会被当成完整取证材料使用。
	logExportAsyncMaxRows = 200000
	// logExportAsyncMaxSpan 异步任务允许的时间跨度；比同步的 31 天宽，
	// 因为异步这条路的意义正是「范围大时排队慢慢导」，但仍要有界以防任务把磁盘写满。
	logExportAsyncMaxSpan = 92 * 24 * time.Hour
	// logExportStaleRunning 回收阈值。必须明显大于 worker 的任务超时（30 分钟），
	// 否则会把还在正常渲染的大任务判成死信，两边同时写同一行。
	logExportStaleRunning = 2 * time.Hour
	logExportErrorMaxLen  = 2000
)

// LogExportQueue 由 *queue.Client 适配（cmd/api 里做一层薄封装）。
// 接口留在这里，HTTP 层不必依赖 Redis 客户端类型，测试可以直接塞一个假队列。
type LogExportQueue interface {
	EnqueueLogExport(ctx context.Context, taskID string) error
}

// LogExportNotifier 导出完成后给发起人发一封信。
// 为 nil 时任务照样成功——没配 SMTP 的开发环境不该把「能导出」变成「必然失败」。
type LogExportNotifier interface {
	SendLogExportDone(ctx context.Context, to, fileName string, rowCount int64, expiresAt string, taskID string) error
}

type LogExportTaskHandler struct {
	db       *gorm.DB
	audit    *audit.Logger
	query    *LogQueryHandler
	queue    LogExportQueue
	notifier LogExportNotifier
	dir      string
	now      func() time.Time
}

func NewLogExportTaskHandler(db *gorm.DB, query *LogQueryHandler, hub ...*audit.Hub) (*LogExportTaskHandler, error) {
	if query == nil {
		return nil, errors.New("log query handler is required")
	}
	logger, err := audit.NewLogger(db, hub...)
	if err != nil {
		return nil, err
	}
	dir := resolveExportDir(os.Getenv("EXPORT_DIR"))
	return &LogExportTaskHandler{db: db, audit: logger, query: query, dir: dir, now: time.Now}, nil
}

// resolveExportDir 把 EXPORT_DIR 绝对化并打日志。
// API 与 worker 是两个进程，相对路径会按各自 cwd 解析成不同目录，
// 表现是「任务显示成功但下载 410」——两侧都把最终路径打出来，排查时一眼能对齐。
func resolveExportDir(raw string) string {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		dir = filepath.Join("data", "exports")
	}
	if !filepath.IsAbs(dir) {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	log.Printf("log export: EXPORT_DIR resolved to %s", dir)
	return dir
}

func (h *LogExportTaskHandler) SetAudit(logger *audit.Logger) {
	if h != nil && logger != nil {
		h.audit = logger
	}
}

func (h *LogExportTaskHandler) SetQueue(q LogExportQueue) {
	if h != nil {
		h.queue = q
	}
}

func (h *LogExportTaskHandler) SetNotifier(n LogExportNotifier) {
	if h != nil {
		h.notifier = n
	}
}

// SetStorageDir 让 worker 与 API 用同一个目录：产物写在 A 处、只读 B 处，
// 表现是「任务显示成功但下载 410」，很难从日志里一眼看出。
func (h *LogExportTaskHandler) SetStorageDir(dir string) {
	if h != nil && strings.TrimSpace(dir) != "" {
		h.dir = resolveExportDir(dir)
	}
}

// logExportView 是台账的对外表示：file_path 是服务端内部文件名，不下发。
type logExportView struct {
	ID           uuid.UUID  `json:"id"`
	LogTable     string     `json:"log_table"`
	Format       string     `json:"format"`
	Status       string     `json:"status"`
	Plain        bool       `json:"plain"`
	RowCount     int64      `json:"row_count"`
	FileName     string     `json:"file_name"`
	Error        string     `json:"error,omitempty"`
	Filters      []string   `json:"filters"`
	ActorID      uuid.UUID  `json:"actor_id"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	Downloadable bool       `json:"downloadable"`
}

func (h *LogExportTaskHandler) view(task model.LogExportTask) logExportView {
	return logExportView{
		ID:           task.ID,
		LogTable:     task.LogTable,
		Format:       task.Format,
		Status:       task.Status,
		Plain:        task.Plain,
		RowCount:     task.RowCount,
		FileName:     task.FileName,
		Error:        task.Error,
		Filters:      filterKeys(decodeFilters(task.Filters)),
		ActorID:      task.ActorID,
		CreatedAt:    task.CreatedAt,
		ExpiresAt:    task.ExpiresAt,
		FinishedAt:   task.FinishedAt,
		Downloadable: task.Status == model.LogExportStatusDone && task.ExpiresAt.After(h.now().UTC()),
	}
}

// Create 受理一次异步导出（POST /api/v1/admin/logs/export-tasks）。
// 查询串与同步导出完全一致（table/format/start/end/筛选条件 + plain），
// 区别只有：超过同步上限不返回 400 而是排队，返回 202 与任务。
func (h *LogExportTaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	actorID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	values := r.URL.Query()
	plain := strings.TrimSpace(values.Get("plain")) == "true"
	spec, err := parseExportSpec(values, plain)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if spec.query.end.Sub(spec.query.start) > logExportAsyncMaxSpan {
		writeError(w, http.StatusBadRequest, "time span exceeds 92 days, split the range into several exports")
		return
	}
	// 明文任务的身份校验放在建任务之前：一旦落库就有产物与下载入口，事后再撤销更麻烦。
	if spec.Plain && !h.query.ActorIsSuperAdmin(r.Context(), actorID) {
		writeError(w, http.StatusForbidden, "plaintext export requires super_admin")
		return
	}
	total, err := h.query.CountExport(spec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	if total > logExportAsyncMaxRows {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("too many rows (%d > %d), split the range into several exports", total, logExportAsyncMaxRows))
		return
	}

	task := model.LogExportTask{
		ID:        uuid.New(),
		ActorID:   actorID,
		LogTable:  spec.Kind,
		Filters:   encodeFilters(spec.Values),
		Format:    spec.Format,
		Status:    model.LogExportStatusPending,
		Plain:     spec.Plain,
		ExpiresAt: h.now().UTC().Add(logExportTaskTTL),
	}
	if err := h.db.WithContext(r.Context()).Create(&task).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "create task failed")
		return
	}

	if h.queue == nil {
		h.markFailed(r.Context(), task.ID, "export queue is not configured (REDIS_ADDR)")
		writeError(w, http.StatusServiceUnavailable, "export queue is not configured")
		return
	}
	if err := h.queue.EnqueueLogExport(r.Context(), task.ID.String()); err != nil {
		h.markFailed(r.Context(), task.ID, "enqueue failed: "+err.Error())
		writeError(w, http.StatusBadGateway, "export queue unavailable, try again later")
		return
	}

	_ = h.auditEntry(r, audit.ActionAdminLogExportCreate, spec.Kind, map[string]interface{}{
		"task_id":        task.ID.String(),
		"format":         spec.Format,
		"plain":          spec.Plain,
		"estimated_rows": total,
		"start":          task.CreatedAt.Format(time.RFC3339),
		"filter":         filterSummary(spec.Values),
	})
	writeJSON(w, http.StatusAccepted, h.view(task))
}

// List 台账列表（GET /api/v1/admin/logs/export-tasks）。默认只看自己的；
// all=true 仅 super_admin 可用——普通管理员能看别人的导出条件就等于能反推谁在查谁的日志。
func (h *LogExportTaskHandler) List(w http.ResponseWriter, r *http.Request) {
	actorID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	values := r.URL.Query()
	q, err := parseLogQueryValues(values)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	db := h.db.WithContext(r.Context()).Model(&model.LogExportTask{})
	if strings.TrimSpace(values.Get("all")) == "true" {
		if !h.query.ActorIsSuperAdmin(r.Context(), actorID) {
			writeError(w, http.StatusForbidden, "listing other admins' export tasks requires super_admin")
			return
		}
		if actor := strings.TrimSpace(values.Get("actor_id")); actor != "" {
			id, err := uuid.Parse(actor)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid actor_id")
				return
			}
			db = db.Where("actor_id = ?", id)
		}
	} else {
		db = db.Where("actor_id = ?", actorID)
	}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	var tasks []model.LogExportTask
	if err := db.Order("created_at desc").Limit(q.limit).Offset(q.offset).Find(&tasks).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	items := make([]logExportView, 0, len(tasks))
	for _, t := range tasks {
		items = append(items, h.view(t))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total})
}

// Download 下发异步导出产物（GET /api/v1/admin/logs/export-tasks/{id}/download）。
//
// 四道门槛缺一不可：登录 + （本人或 super_admin）+ status=done + 未过 expires_at。
// 下载是敏感读，每次单独留痕（同一条台账被反复下载也必须反复可见）。
func (h *LogExportTaskHandler) Download(w http.ResponseWriter, r *http.Request) {
	actorID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	var task model.LogExportTask
	if err := h.db.WithContext(r.Context()).First(&task, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "task not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	if task.ActorID != actorID && !h.query.ActorIsSuperAdmin(r.Context(), actorID) {
		// 403 而不是 404：管理员需要知道「任务存在但你没权限」，
		// 否则会反复重试一个根本不存在的下载。任务 ID 本身不可猜测（UUIDv4）。
		writeError(w, http.StatusForbidden, "not your export task")
		return
	}
	switch task.Status {
	case model.LogExportStatusDone:
	case model.LogExportStatusExpired:
		writeError(w, http.StatusGone, "download link expired")
		return
	case model.LogExportStatusFailed:
		writeError(w, http.StatusConflict, "export task failed")
		return
	default:
		writeError(w, http.StatusConflict, "export task is still running")
		return
	}
	if !task.ExpiresAt.After(h.now().UTC()) {
		h.expire(r.Context(), task.ID)
		writeError(w, http.StatusGone, "download link expired")
		return
	}
	path, err := h.resolvePath(task.FilePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "stored file path is invalid")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		// 文件没了但台账还说 done：清理作业跑过、或者磁盘被动过。
		// 把状态收敛成 expired，前端就不会继续给一个必然失败的下载按钮。
		h.expire(r.Context(), task.ID)
		writeError(w, http.StatusGone, "export file has been cleaned up")
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read failed")
		return
	}

	_ = h.auditEntry(r, audit.ActionAdminLogExportDownload, task.LogTable, map[string]interface{}{
		"task_id":   task.ID.String(),
		"format":    task.Format,
		"plain":     task.Plain,
		"rows":      task.RowCount,
		"file_name": task.FileName,
	})
	w.Header().Set("Content-Type", logexport.ContentType(task.Format))
	w.Header().Set("Content-Disposition", `attachment; filename="`+task.FileName+`"`)
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", stat.Size()))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

// RunTask 执行一次异步导出（worker 侧入口）。
//
// 领取是原子的：只有把 pending 改成 running 的那个进程会真正去查数据、渲染文件，
// 重复投递（asynq at-least-once）或 API/worker 同时触发都不会产出两份产物。
func (h *LogExportTaskHandler) RunTask(ctx context.Context, taskID string) error {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return err
	}
	res := h.db.WithContext(ctx).Model(&model.LogExportTask{}).
		Where("id = ? AND status = ?", id, model.LogExportStatusPending).
		Update("status", model.LogExportStatusRunning)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return nil
	}
	var task model.LogExportTask
	if err := h.db.WithContext(ctx).First(&task, "id = ?", id).Error; err != nil {
		return err
	}
	if err := h.runExport(ctx, &task); err != nil {
		h.markFailed(ctx, task.ID, err.Error())
		return err
	}
	return nil
}

func (h *LogExportTaskHandler) runExport(ctx context.Context, task *model.LogExportTask) error {
	// 以台账为准的两个字段：格式与明文。条件里如果被改过（比如有人直接改库），
	// 也不能让任务导出比发起人当时权限更多的内容。
	spec, err := parseExportSpec(decodeFilters(task.Filters), task.Plain)
	if err != nil {
		return err
	}
	if spec.Format != task.Format {
		return fmt.Errorf("stored format %s does not match task format %s", spec.Format, task.Format)
	}
	table, err := h.query.RenderExport(spec, logExportAsyncMaxRows)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := table.Write(&buf, spec.Format); err != nil {
		return err
	}
	dir, err := h.ensureDir()
	if err != nil {
		return err
	}
	name := task.ID.String() + "." + spec.Format
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
		return err
	}
	finished := h.now().UTC()
	fileName := table.Filename(spec.meta.prefix, spec.Format, task.CreatedAt, task.ID.String())
	if err := h.db.WithContext(ctx).Model(task).Updates(map[string]interface{}{
		"status":      model.LogExportStatusDone,
		"row_count":   int64(len(table.Rows)),
		"file_path":   name,
		"file_name":   fileName,
		"error":       "",
		"finished_at": finished,
	}).Error; err != nil {
		return err
	}
	task.Status = model.LogExportStatusDone
	task.RowCount = int64(len(table.Rows))
	task.FileName = fileName
	task.FinishedAt = &finished
	h.notify(ctx, task, fileName)
	return nil
}

// CleanupTasks 过期产物清理 + 崩溃残留回收（worker 定时任务）。
// 台账行一律保留：删掉行就没有人能从审计之外回答「这份导出存在过、被谁下载过」。
func (h *LogExportTaskHandler) CleanupTasks(ctx context.Context) error {
	now := h.now().UTC()
	var expired []model.LogExportTask
	if err := h.db.WithContext(ctx).
		Where("status = ? AND expires_at < ?", model.LogExportStatusDone, now).
		Limit(500).Find(&expired).Error; err != nil {
		return err
	}
	for _, task := range expired {
		if path, err := h.resolvePath(task.FilePath); err == nil {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("log export: remove %s failed: %v", path, err)
			}
		}
		if err := h.expire(ctx, task.ID); err != nil {
			log.Printf("log export: mark task %s expired failed: %v", task.ID, err)
		}
	}
	// running 超过阈值：worker 崩了或任务被强杀，这一行永远不会自己变终态。
	// pending 不回收——队列只是还没投递到，回收会把正常排队误判成失败。
	res := h.db.WithContext(ctx).Model(&model.LogExportTask{}).
		Where("status = ? AND updated_at < ?", model.LogExportStatusRunning, now.Add(-logExportStaleRunning)).
		Updates(map[string]interface{}{
			"status": model.LogExportStatusFailed,
			"error":  "task interrupted (worker restart or timeout), submit a new export",
		})
	return res.Error
}

func (h *LogExportTaskHandler) expire(ctx context.Context, id uuid.UUID) error {
	return h.db.WithContext(ctx).Model(&model.LogExportTask{}).
		Where("id = ? AND status = ?", id, model.LogExportStatusDone).
		Update("status", model.LogExportStatusExpired).Error
}

func (h *LogExportTaskHandler) markFailed(ctx context.Context, id uuid.UUID, reason string) {
	err := h.db.WithContext(ctx).Model(&model.LogExportTask{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status": model.LogExportStatusFailed,
		"error":  clampString(reason, logExportErrorMaxLen),
	}).Error
	if err != nil {
		log.Printf("log export: mark task %s failed: %v", id, err)
	}
}

func (h *LogExportTaskHandler) notify(ctx context.Context, task *model.LogExportTask, fileName string) {
	if h.notifier == nil {
		return
	}
	var email string
	if err := h.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", task.ActorID).
		Select("email").Scan(&email).Error; err != nil || email == "" {
		log.Printf("log export: no email for actor %s, skip notification", task.ActorID)
		return
	}
	if err := h.notifier.SendLogExportDone(ctx, email, fileName, task.RowCount, task.ExpiresAt.Format(time.RFC3339), task.ID.String()); err != nil {
		log.Printf("log export: notification to %s failed: %v", email, err)
	}
}

func (h *LogExportTaskHandler) ensureDir() (string, error) {
	// 0700 而不是 0755：这个目录里有导出产物，同机其它进程不该读得到。
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return "", err
	}
	return h.dir, nil
}

// resolvePath 只接受不带目录分隔的文件名。台账理论上可被直接改库，
// file_path 里塞 "../../etc/passwd" 这类值时必须在这里挡住。
func (h *LogExportTaskHandler) resolvePath(stored string) (string, error) {
	base := filepath.Base(strings.TrimSpace(stored))
	if base == "" || base == "." || base == ".." || base != strings.TrimSpace(stored) || strings.ContainsAny(stored, `/\`) {
		return "", fmt.Errorf("invalid stored file path")
	}
	return filepath.Join(h.dir, base), nil
}

func (h *LogExportTaskHandler) auditEntry(r *http.Request, action, target string, detail map[string]interface{}) error {
	if h.audit == nil {
		return nil
	}
	actorID, ok := middleware.UserID(r)
	if !ok {
		return nil
	}
	return h.audit.Log(r.Context(), audit.Entry{
		ActorID:   &actorID,
		Action:    action,
		Resource:  target,
		IPAddress: security.ClientIP(r),
		UserAgent: r.UserAgent(),
		Metadata:  detail,
	})
}

// encodeFilters 把查询串按「键→首值」存进 JSONB。多值参数（同一 key 出现两次）
// 在现有解析里本来就只取第一个，存成数组只会给人一种「异步能导多个值」的错觉。
func encodeFilters(values map[string][]string) datatypes.JSON {
	slim := make(map[string]string, len(values))
	for key, list := range values {
		if len(list) > 0 && strings.TrimSpace(list[0]) != "" {
			slim[key] = list[0]
		}
	}
	raw, err := json.Marshal(slim)
	if err != nil {
		return datatypes.JSON([]byte(`{}`))
	}
	return datatypes.JSON(raw)
}

func decodeFilters(raw datatypes.JSON) map[string][]string {
	var slim map[string]string
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &slim)
	}
	out := make(map[string][]string, len(slim))
	for key, value := range slim {
		out[key] = []string{value}
	}
	return out
}

// filterKeys 台账里存了哪些条件（只给键名，不给值）：列表页要能看出
// 「这个任务当时带过 user_id」，而具体值不必在列表里重复暴露。
func filterKeys(values map[string][]string) []string {
	keys := make([]string, 0, len(values))
	for _, key := range []string{"table", "start", "end", "user_id", "asset_id", "api_key_id", "admin_id", "target_id", "actor_id", "action", "violation_type", "method", "endpoint", "status", "target_type", "resource", "result", "min_latency_ms"} {
		if len(values[key]) > 0 && strings.TrimSpace(values[key][0]) != "" {
			keys = append(keys, key)
		}
	}
	return keys
}
