package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

// 异步导出的测试全部跑在内存 SQLite 上：被测的是「状态机 + 权限 + 产物落地」，
// 不是 Postgres 的 SQL 方言（查询方言由 log_tables_integration_test.go 用真库覆盖）。
// 与真库那条路各管一半，才不会把一个状态机 bug 藏成「CI 绿了」。

type logExportTestEnv struct {
	db    *gorm.DB
	h     *LogExportTaskHandler
	q     *LogQueryHandler
	dir   string
	queue *fakeExportQueue
	mails *fakeNotifier
}

type fakeExportQueue struct {
	ids []string
	err error
}

func (f *fakeExportQueue) EnqueueLogExport(_ context.Context, taskID string) error {
	if f.err != nil {
		return f.err
	}
	f.ids = append(f.ids, taskID)
	return nil
}

type fakeNotifier struct {
	to       string
	fileName string
	rows     int64
}

func (f *fakeNotifier) SendLogExportDone(_ context.Context, to, fileName string, rowCount int64, _ string, _ string) error {
	f.to, f.fileName, f.rows = to, fileName, rowCount
	return nil
}

func newLogExportTestEnv(t *testing.T) *logExportTestEnv {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	ddl := []string{
		// 列必须齐 model.User 会被 gorm 引用的部分：软删列 deleted_at 缺失时，
		// 「查角色」会直接报错，而代码把错误当成「不是超管」，测试就会假失败。
		`CREATE TABLE users (id BLOB PRIMARY KEY, email TEXT, nickname TEXT NOT NULL DEFAULT '', ` +
			`password_hash TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT 'user', ` +
			`banned_at DATETIME, token_version INTEGER NOT NULL DEFAULT 0, ` +
			`created_at DATETIME, updated_at DATETIME, deleted_at DATETIME)`,
		`CREATE TABLE log_export_tasks (id TEXT PRIMARY KEY, actor_id TEXT NOT NULL, log_table TEXT NOT NULL,
			filters TEXT NOT NULL DEFAULT '{}', format TEXT NOT NULL DEFAULT 'txt', status TEXT NOT NULL DEFAULT 'pending',
			plain INTEGER NOT NULL DEFAULT 0, row_count INTEGER NOT NULL DEFAULT 0, file_path TEXT NOT NULL DEFAULT '',
			file_name TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '', created_at DATETIME, updated_at DATETIME,
			expires_at DATETIME NOT NULL, finished_at DATETIME)`,
		`CREATE TABLE user_action_logs (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, action TEXT NOT NULL,
			ip_address TEXT, user_agent TEXT, detail TEXT, created_at DATETIME)`,
		`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, actor_id TEXT, actor_role TEXT, action TEXT,
			resource TEXT, resource_id TEXT, result TEXT, status_code INTEGER, request_id TEXT,
			ip_address TEXT, after TEXT, created_at DATETIME)`,
		// api-access 这条表要覆盖「状态码 / 耗时」这类范围条件，列必须和 model.ApiAccessLog 对齐，
		// 少一列就是 gorm 的 no such column 假失败。
		`CREATE TABLE api_access_logs (id TEXT PRIMARY KEY, api_key_id TEXT, project_id TEXT, user_id TEXT,
			endpoint TEXT NOT NULL DEFAULT '', method TEXT NOT NULL DEFAULT '', status_code INTEGER,
			latency_ms INTEGER, ip_address TEXT, user_agent TEXT NOT NULL DEFAULT '',
			referer TEXT NOT NULL DEFAULT '', query_string TEXT NOT NULL DEFAULT '', created_at DATETIME)`,
	}
	for _, stmt := range ddl {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	query, err := NewLogQueryHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewLogExportTaskHandler(db, query)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	h.SetStorageDir(dir)
	queue := &fakeExportQueue{}
	mails := &fakeNotifier{}
	h.SetQueue(queue)
	h.SetNotifier(mails)
	return &logExportTestEnv{db: db, h: h, q: query, dir: dir, queue: queue, mails: mails}
}

func asUser(method, target string, actor uuid.UUID, pathValues map[string]string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserIDContextKey, actor))
	for key, value := range pathValues {
		r.SetPathValue(key, value)
	}
	return r
}

func (e *logExportTestEnv) seedUserAction(t *testing.T, userID uuid.UUID, action string, at time.Time) {
	t.Helper()
	if err := e.db.Exec(
		`INSERT INTO user_action_logs (id, user_id, action, ip_address, user_agent, detail, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.New().String(), userID.String(), action, "203.0.113.9", "curl/8", `{}`, at,
	).Error; err != nil {
		t.Fatalf("seed user action: %v", err)
	}
}

func (e *logExportTestEnv) seedUser(t *testing.T, id uuid.UUID, email, role string) {
	t.Helper()
	// 用 gorm 写而不是手写 SQL：生产代码按 uuid.UUID 作为参数查这张表，
	// 测试若把 ID 存成字符串，SQLite 里就查不到，表现是「超管被当成无权限」这种假失败。
	if err := e.db.Exec(`INSERT INTO users (id, email, role) VALUES (?, ?, ?)`, id, email, role).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
}

func (e *logExportTestEnv) newTask(actor uuid.UUID, values string, plain bool) model.LogExportTask {
	slim := map[string]string{}
	for _, pair := range strings.Split(values, "&") {
		key, value, _ := strings.Cut(pair, "=")
		slim[key] = value
	}
	raw, _ := json.Marshal(slim)
	task := model.LogExportTask{
		ID:        uuid.New(),
		ActorID:   actor,
		LogTable:  slim["table"],
		Filters:   datatypes.JSON(raw),
		Format:    slim["format"],
		Status:    model.LogExportStatusPending,
		Plain:     plain,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(logExportTaskTTL),
	}
	return task
}

func (e *logExportTestEnv) create(t *testing.T, task model.LogExportTask) {
	t.Helper()
	if err := e.db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}
}

// TestRunTaskWritesFileAndNotifies 覆盖异步导出的主链路：领取 → 渲染 → 落盘 → 台账 → 通知。
func TestRunTaskWritesFileAndNotifies(t *testing.T) {
	env := newLogExportTestEnv(t)
	actor := uuid.New()
	user := uuid.New()
	env.seedUserAction(t, user, "asset.upload", time.Now().UTC())
	env.seedUserAction(t, user, "asset.delete", time.Now().UTC())
	env.seedUser(t, actor, "export-owner@example.test", "admin")
	task := env.newTask(actor, "table=user-actions&format=txt", false)
	env.create(t, task)

	if err := env.h.RunTask(context.Background(), task.ID.String()); err != nil {
		t.Fatalf("RunTask: %v", err)
	}

	var got model.LogExportTask
	if err := env.db.First(&got, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.LogExportStatusDone {
		t.Fatalf("status = %s, want done (error=%q)", got.Status, got.Error)
	}
	if got.RowCount != 2 {
		t.Fatalf("row_count = %d, want 2", got.RowCount)
	}
	body, err := os.ReadFile(filepath.Join(env.dir, got.FilePath))
	if err != nil {
		t.Fatalf("产物读不到: %v", err)
	}
	// BOM 是 logexport 渲染 TXT 时加的：读到它才证明异步这条路真的复用了同一个渲染器，
	// 而不是自己拼了一遍字符串（那样公式转义与长度裁剪都会悄悄丢掉）。
	if !bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("产物不是 logexport 渲染出来的（缺 UTF-8 BOM）：%q", string(body))
	}
	if !strings.Contains(string(body), "asset.upload") || !strings.Contains(string(body), "asset.delete") {
		t.Fatalf("产物缺少预期行：%s", string(body))
	}
	info, err := os.Stat(filepath.Join(env.dir, got.FilePath))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("产物权限 = %v, want 0600", info.Mode().Perm())
	}
	if env.mails.to != "export-owner@example.test" || env.mails.rows != 2 {
		t.Fatalf("完成通知没按发起人发出：%+v", env.mails)
	}
	if !strings.HasSuffix(got.FileName, ".txt") || got.FileName == "" {
		t.Fatalf("file_name = %q, want 以 .txt 结尾的展示名", got.FileName)
	}
}

// TestRunTaskClaimIsIdempotent 钉住 at-least-once 语义：重复投递不得产出第二份产物。
func TestRunTaskClaimIsIdempotent(t *testing.T) {
	env := newLogExportTestEnv(t)
	actor := uuid.New()
	user := uuid.New()
	env.seedUserAction(t, user, "asset.upload", time.Now().UTC())
	task := env.newTask(actor, "table=user-actions&format=txt", false)
	env.create(t, task)

	if err := env.h.RunTask(context.Background(), task.ID.String()); err != nil {
		t.Fatal(err)
	}
	var first model.LogExportTask
	if err := env.db.First(&first, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(env.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("首轮执行后目录里有 %d 个文件, want 1", len(entries))
	}
	if err := env.h.RunTask(context.Background(), task.ID.String()); err != nil {
		t.Fatalf("重复投递应幂等返回: %v", err)
	}
	entries, _ = os.ReadDir(env.dir)
	if len(entries) != 1 {
		t.Fatalf("重复投递后目录里有 %d 个文件, want 仍是 1", len(entries))
	}
	var second model.LogExportTask
	if err := env.db.First(&second, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if second.FinishedAt == nil || !second.FinishedAt.Equal(*first.FinishedAt) {
		t.Fatalf("重复执行改写了 finished_at：%v -> %v", first.FinishedAt, second.FinishedAt)
	}
}

// TestRunTaskUnknownTableFailsLoudly：台账里的表名若不在白名单（改库/脏数据），
// 任务必须进 failed 而不是产出一个空文件让人以为「这个范围确实没数据」。
func TestRunTaskUnknownTableFailsLoudly(t *testing.T) {
	env := newLogExportTestEnv(t)
	task := env.newTask(uuid.New(), "table=secrets&format=txt", false)
	task.LogTable = "secrets"
	env.create(t, task)

	if err := env.h.RunTask(context.Background(), task.ID.String()); err == nil {
		t.Fatal("未知表名应返回错误")
	}
	var got model.LogExportTask
	if err := env.db.First(&got, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.LogExportStatusFailed || got.Error == "" {
		t.Fatalf("status=%s error=%q, want failed 且带原因", got.Status, got.Error)
	}
	if _, err := os.Stat(filepath.Join(env.dir, got.FilePath)); got.FilePath != "" && err == nil {
		t.Fatal("失败的任务不该留下产物文件")
	}
}

func TestDownloadGating(t *testing.T) {
	env := newLogExportTestEnv(t)
	owner := uuid.New()
	other := uuid.New()
	super := uuid.New()
	user := uuid.New()
	env.seedUserAction(t, user, "asset.upload", time.Now().UTC())
	for _, stmt := range []struct {
		id   uuid.UUID
		role string
	}{{other, "admin"}, {super, "super_admin"}} {
		env.seedUser(t, stmt.id, fmt.Sprintf("%s@example.test", stmt.role), stmt.role)
	}
	task := env.newTask(owner, "table=user-actions&format=txt", false)
	env.create(t, task)
	if err := env.h.RunTask(context.Background(), task.ID.String()); err != nil {
		t.Fatal(err)
	}

	t.Run("本人可下载", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.h.Download(rec, asUser(http.MethodGet, "/api/v1/admin/logs/export-tasks/x/download", owner,
			map[string]string{"id": task.ID.String()}))
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
			t.Fatalf("Content-Disposition = %q", cd)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("产物响应必须 no-store，否则共享缓存会留下个人信息")
		}
	})

	t.Run("非本人非超管拒绝", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.h.Download(rec, asUser(http.MethodGet, "/api/v1/admin/logs/export-tasks/x/download", other,
			map[string]string{"id": task.ID.String()}))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d, want 403 body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("超管可代取", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.h.Download(rec, asUser(http.MethodGet, "/api/v1/admin/logs/export-tasks/x/download", super,
			map[string]string{"id": task.ID.String()}))
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("未完成不可下载", func(t *testing.T) {
		pending := env.newTask(owner, "table=user-actions&format=txt", false)
		env.create(t, pending)
		rec := httptest.NewRecorder()
		env.h.Download(rec, asUser(http.MethodGet, "/api/v1/admin/logs/export-tasks/x/download", owner,
			map[string]string{"id": pending.ID.String()}))
		if rec.Code != http.StatusConflict {
			t.Fatalf("status=%d, want 409", rec.Code)
		}
	})

	t.Run("过期链接拒绝并把台账收敛", func(t *testing.T) {
		expired := env.newTask(owner, "table=user-actions&format=txt", false)
		expired.Status = model.LogExportStatusDone
		expired.FilePath = uuid.New().String() + ".txt"
		expired.ExpiresAt = time.Now().UTC().Add(-time.Minute)
		env.create(t, expired)
		rec := httptest.NewRecorder()
		env.h.Download(rec, asUser(http.MethodGet, "/api/v1/admin/logs/export-tasks/x/download", owner,
			map[string]string{"id": expired.ID.String()}))
		if rec.Code != http.StatusGone {
			t.Fatalf("status=%d, want 410", rec.Code)
		}
		var got model.LogExportTask
		if err := env.db.First(&got, "id = ?", expired.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.Status != model.LogExportStatusExpired {
			t.Fatalf("status = %s, want expired（台账不能再挂着一个必然失败的下载按钮）", got.Status)
		}
	})
}

func TestCleanupTasksRemovesExpiredFilesAndReclaimsStaleRunning(t *testing.T) {
	env := newLogExportTestEnv(t)
	actor := uuid.New()
	user := uuid.New()
	env.seedUserAction(t, user, "asset.upload", time.Now().UTC())

	done := env.newTask(actor, "table=user-actions&format=txt", false)
	env.create(t, done)
	if err := env.h.RunTask(context.Background(), done.ID.String()); err != nil {
		t.Fatal(err)
	}
	var stored model.LogExportTask
	if err := env.db.First(&stored, "id = ?", done.ID).Error; err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(env.dir, stored.FilePath)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("产物应先存在: %v", err)
	}
	if err := env.db.Model(&model.LogExportTask{}).Where("id = ?", done.ID).
		Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}

	// 还在 pending 的任务不能被判死：队列只是还没投递到。
	waiting := env.newTask(actor, "table=user-actions&format=txt", false)
	waiting.CreatedAt = time.Now().UTC().Add(-3 * time.Hour)
	waiting.UpdatedAt = time.Now().UTC().Add(-3 * time.Hour)
	env.create(t, waiting)

	stale := env.newTask(actor, "table=user-actions&format=txt", false)
	stale.Status = model.LogExportStatusRunning
	stale.UpdatedAt = time.Now().UTC().Add(-3 * time.Hour)
	env.create(t, stale)

	if err := env.h.CleanupTasks(context.Background()); err != nil {
		t.Fatalf("CleanupTasks: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("过期产物必须删掉，现在还在：%v", err)
	}
	var gotExpired, gotStale, gotWaiting model.LogExportTask
	if err := env.db.First(&gotExpired, "id = ?", done.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotExpired.Status != model.LogExportStatusExpired {
		t.Fatalf("过期任务 status = %s, want expired", gotExpired.Status)
	}
	if err := env.db.First(&gotStale, "id = ?", stale.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotStale.Status != model.LogExportStatusFailed || !strings.Contains(gotStale.Error, "interrupted") {
		t.Fatalf("崩溃残留 status=%s error=%q, want failed + 可诊断原因", gotStale.Status, gotStale.Error)
	}
	if err := env.db.First(&gotWaiting, "id = ?", waiting.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotWaiting.Status != model.LogExportStatusPending {
		t.Fatalf("排队中的任务被误判为 %s", gotWaiting.Status)
	}
}

// TestCreateAcceptsWhatSyncExportRejects 是 Spec「大数据量走异步」的正例：
// 同一条件同步导出会因超过 31 天跨度被拒，异步这条路必须受理成任务而不是 400。
func TestCreateAcceptsWhatSyncExportRejects(t *testing.T) {
	env := newLogExportTestEnv(t)
	actor := uuid.New()
	env.seedUser(t, actor, "creator@example.test", "admin")
	user := uuid.New()
	env.seedUserAction(t, user, "asset.upload", time.Now().UTC())

	target := "/api/v1/admin/logs/export-tasks?table=user-actions&format=txt&start=2026-08-01&end=2026-09-30"
	spec, err := parseExportSpec(httptest.NewRequest(http.MethodGet, target, nil).URL.Query(), false)
	if err != nil {
		t.Fatal(err)
	}
	// 先证明这组条件真的超上限，否则「异步受理」这条断言是同义反复。
	if spec.query.end.Sub(spec.query.start) <= logExportMaxSpan {
		t.Fatal("用例条件没超过同步上限，证明不了「异步承接」")
	}

	rec := httptest.NewRecorder()
	env.h.Create(rec, asUser(http.MethodPost, target, actor, nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var view logExportView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Status != model.LogExportStatusPending || len(env.queue.ids) != 1 || env.queue.ids[0] != view.ID.String() {
		t.Fatalf("任务没排队：view=%+v queue=%v", view, env.queue.ids)
	}
	if view.Plain {
		t.Fatal("plain 默认必须为 false")
	}
	var stored model.LogExportTask
	if err := env.db.First(&stored, "id = ?", view.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.ActorID != actor || stored.LogTable != "user-actions" || stored.Format != "txt" {
		t.Fatalf("台账内容与请求不一致： %+v", stored)
	}
	if strings.Contains(string(stored.Filters), "password") {
		t.Fatal("筛选快照里不该出现凭证类参数")
	}
}

func TestCreateRejections(t *testing.T) {
	env := newLogExportTestEnv(t)
	admin := uuid.New()
	super := uuid.New()
	for _, item := range []struct {
		id   uuid.UUID
		role string
	}{{admin, "admin"}, {super, "super_admin"}} {
		env.seedUser(t, item.id, item.role+"@example.test", item.role)
	}

	cases := []struct {
		name   string
		target string
		actor  uuid.UUID
		want   int
	}{
		{"未知表名", "/api/v1/admin/logs/export-tasks?table=nope", admin, http.StatusBadRequest},
		{"未知格式", "/api/v1/admin/logs/export-tasks?table=user-actions&format=pdf", admin, http.StatusBadRequest},
		{"结束早于开始", "/api/v1/admin/logs/export-tasks?table=user-actions&start=2026-06-10&end=2026-06-01", admin, http.StatusBadRequest},
		{"跨度超过 92 天", "/api/v1/admin/logs/export-tasks?table=user-actions&start=2020-01-01&end=2026-06-01", admin, http.StatusBadRequest},
		{"普通管理员申请明文", "/api/v1/admin/logs/export-tasks?table=user-actions&plain=true", admin, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			env.h.Create(rec, asUser(http.MethodPost, tc.target, tc.actor, nil))
			if rec.Code != tc.want {
				t.Fatalf("status=%d, want %d body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	t.Run("超管可以申请明文", func(t *testing.T) {
		rec := httptest.NewRecorder()
		env.h.Create(rec, asUser(http.MethodPost,
			"/api/v1/admin/logs/export-tasks?table=user-actions&plain=true", super, nil))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var view logExportView
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		if !view.Plain {
			t.Fatal("台账没记住 plain")
		}
	})

	t.Run("队列不可用时不得留下 pending", func(t *testing.T) {
		broken := newLogExportTestEnv(t)
		broken.queue.err = os.ErrDeadlineExceeded
		rec := httptest.NewRecorder()
		broken.h.Create(rec, asUser(http.MethodPost,
			"/api/v1/admin/logs/export-tasks?table=user-actions", admin, nil))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status=%d, want 502 body=%s", rec.Code, rec.Body.String())
		}
		// 台账不能留下永远等不到结果的 pending：入队失败的那一行必须已经收敛成 failed。
		var tasks []model.LogExportTask
		if err := broken.db.Find(&tasks).Error; err != nil {
			t.Fatal(err)
		}
		if len(tasks) != 1 {
			t.Fatalf("台账行数 = %d, want 1", len(tasks))
		}
		if tasks[0].Status != model.LogExportStatusFailed || tasks[0].Error == "" {
			t.Fatalf("入队失败后 status=%s error=%q, want failed 且带原因", tasks[0].Status, tasks[0].Error)
		}
	})
}

// TestParseExportSpecSharedByBothPaths 钉住「同步与异步共用同一份解析」：
// 同一串查询条件必须得到同样的表、格式与筛选，否则审计里记的条件和异步实际导的行会漂移。
func TestParseExportSpecSharedByBothPaths(t *testing.T) {
	env := newLogExportTestEnv(t)
	target := "/api/v1/admin/logs/export?table=api-access&format=xlsx&start=2026-09-01T00:00:00Z&end=2026-09-02T00:00:00Z&status=5xx&min_latency_ms=1200"
	r := httptest.NewRequest(http.MethodGet, target, nil)
	syncSpec, err := parseExportSpec(r.URL.Query(), false)
	if err != nil {
		t.Fatal(err)
	}
	// 把条件按台账的存法走一遍 encode/decode，再解析一次——这正是 worker 重放时经过的路径。
	asyncSpec, err := parseExportSpec(decodeFilters(encodeFilters(r.URL.Query())), false)
	if err != nil {
		t.Fatal(err)
	}
	if syncSpec.Kind != asyncSpec.Kind || syncSpec.Format != asyncSpec.Format {
		t.Fatalf("表/格式漂移：%+v vs %+v", syncSpec, asyncSpec)
	}
	if !syncSpec.query.start.Equal(asyncSpec.query.start) || !syncSpec.query.end.Equal(asyncSpec.query.end) {
		t.Fatalf("时间范围漂移：%v vs %v", syncSpec.query.start, asyncSpec.query.end)
	}
	if len(syncSpec.query.filters) != len(asyncSpec.query.filters) {
		t.Fatalf("筛选条数漂移：%d vs %d", len(syncSpec.query.filters), len(asyncSpec.query.filters))
	}
	// extra（状态码/耗时）不直接可比，用两条路径查同一批行来证明口径一致。
	syncCount, err := env.q.CountExport(syncSpec)
	if err != nil {
		t.Fatal(err)
	}
	asyncCount, err := env.q.CountExport(asyncSpec)
	if err != nil {
		t.Fatal(err)
	}
	if syncCount != asyncCount {
		t.Fatalf("同一条件两条路径行数不同：%d vs %d", syncCount, asyncCount)
	}
}

// TestResolveExportDir 钉住「API 与 worker 必须落到同一个目录」这条最容易踩的坑。
func TestResolveExportDir(t *testing.T) {
	abs := resolveExportDir(t.TempDir())
	if !filepath.IsAbs(abs) {
		t.Fatalf("resolveExportDir 应返回绝对路径：%s", abs)
	}
	got := resolveExportDir("  ")
	if !filepath.IsAbs(got) || filepath.Base(got) != "exports" {
		t.Fatalf("空 EXPORT_DIR 应落到 data/exports 的绝对路径：%s", got)
	}
}

func TestResolvePathRejectsTraversal(t *testing.T) {
	env := newLogExportTestEnv(t)
	for _, bad := range []string{"", ".", "..", "../../etc/passwd", "/etc/passwd", "sub/dir.txt"} {
		if _, err := env.h.resolvePath(bad); err == nil {
			t.Fatalf("file_path=%q 应被拒绝", bad)
		}
	}
	good, err := env.h.resolvePath(uuid.New().String() + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(good) != env.dir {
		t.Fatalf("路径落在导出目录之外：%s", good)
	}
}
