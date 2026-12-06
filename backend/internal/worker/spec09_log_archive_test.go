package worker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// newArchiveDB 用 sqlite 复现归档链路所需的三张表（不依赖远程库即可跑这条数据销毁回归）。
func newArchiveDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE violation_logs (id TEXT PRIMARY KEY, asset_id TEXT, user_id TEXT, violation_type TEXT NOT NULL, detail BLOB NOT NULL DEFAULT '{}', created_at DATETIME)`,
		`CREATE TABLE log_retention_policies (log_table TEXT PRIMARY KEY, online_days INTEGER NOT NULL, backup_days INTEGER NOT NULL, archive_enabled INTEGER NOT NULL DEFAULT 1, note TEXT NOT NULL DEFAULT '', updated_at DATETIME)`,
		`CREATE TABLE log_archive_jobs (id TEXT PRIMARY KEY, log_table TEXT NOT NULL, period_start DATETIME, period_end DATETIME, row_count INTEGER NOT NULL DEFAULT 0, object_key TEXT NOT NULL DEFAULT '', storage_config_id TEXT, size_bytes INTEGER NOT NULL DEFAULT 0, sha256 TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'pending', error TEXT NOT NULL DEFAULT '', created_at DATETIME, updated_at DATETIME)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	return db
}

func seedViolationRow(t *testing.T, db *gorm.DB, at time.Time) {
	t.Helper()
	err := db.Exec(`INSERT INTO violation_logs (id, violation_type, detail, created_at) VALUES (?,?,?,?)`,
		uuid.NewString(), "reported", []byte(`{"reason":"porn"}`), at).Error
	if err != nil {
		t.Fatal(err)
	}
}

func countViolations(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var remaining int64
	if err := db.Table("violation_logs").Count(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	return remaining
}

// S-39 回归：导出用 Limit(maxRows)、删除却按整个窗口时，一个窗口装不下的行会被
// 「没进备份就 DELETE」直接销毁（外部可触发：制造大量日志把一个窗口撑爆）。
// 修复后窗口先收缩到可完整导出的边界，删除量必须始终等于已备份并校验过的行数。
func TestLogArchiveNeverDeletesUnexportedRows(t *testing.T) {
	db := newArchiveDB(t)
	ctx := context.Background()
	base := time.Now().Add(-400 * 24 * time.Hour).UTC().Truncate(time.Second)
	const total = 7
	times := make([]time.Time, total)
	for i := 0; i < total; i++ {
		times[i] = base.Add(time.Duration(i) * time.Minute)
		seedViolationRow(t, db, times[i])
	}
	restore := useArchivePolicy(t, db, "violation_logs", 180, 180, true)
	t.Cleanup(restore)

	dir := t.TempDir()
	engine, err := storage.NewLocalStorage(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewLogArchiveWorker(db, localResolver{id: uuid.New(), engine: engine})
	if err != nil {
		t.Fatal(err)
	}
	w.maxRows = 3

	if err := w.archiveTable(ctx, "violation_logs"); err != nil {
		t.Fatalf("archive: %v", err)
	}

	var job model.LogArchiveJob
	if err := db.First(&job).Error; err != nil {
		t.Fatalf("archive job not recorded: %v", err)
	}
	// 核心不变量：删除的行必须全部在备份里 —— 窗口被截断时只删「已完整导出」的那一段。
	if job.RowCount != 2 {
		t.Fatalf("row_count=%d want 2（maxRows=3 时窗口应收缩到 3 的行边界，只删前 2 行）", job.RowCount)
	}
	if !job.PeriodEnd.Equal(times[2]) {
		t.Fatalf("period_end=%s want %s（第 maxRows 行本身留给下一轮）", job.PeriodEnd.UTC(), times[2].UTC())
	}
	if remaining := countViolations(t, db); remaining != total-2 {
		t.Fatalf("remaining=%d want %d（存在未备份即销毁的行）", remaining, total-2)
	}
	var inWindow int64
	if err := db.Table("violation_logs").
		Where("created_at >= ? AND created_at < ?", job.PeriodStart, job.PeriodEnd).Count(&inWindow).Error; err != nil {
		t.Fatal(err)
	}
	if inWindow != 0 {
		t.Fatalf("已声明备份的区间 [%s,%s) 内仍有 %d 行未删除，台账与数据不一致", job.PeriodStart, job.PeriodEnd, inWindow)
	}
	if job.Status != "purged" || job.SHA256 == "" {
		t.Fatalf("job status=%s sha256=%q want purged + 校验值", job.Status, job.SHA256)
	}
	if _, err := os.Stat(dir + "/" + job.ObjectKey); err != nil {
		t.Fatalf("备份对象缺失: %v", err)
	}

	// 下一轮的窗口从收缩后的边界继续，剩余 5 行仍会被拆成两个可完整导出的窗口（不漏不重）。
	next, err := w.shrinkWindow(ctx, "violation_logs", job.PeriodEnd, base.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !next.Equal(times[4]) {
		t.Fatalf("next boundary=%s want %s", next.UTC(), times[4].UTC())
	}
}

// S-39 的另一半：单一时间戳上的行数就超过 maxRows 时，任何删除都会销毁未导出的行，
// 必须停下来报错并把数据留在库里（fail-closed，绝不静默销毁取证数据）。
func TestLogArchiveRefusesWhenOneTimestampExceedsBatch(t *testing.T) {
	db := newArchiveDB(t)
	ctx := context.Background()
	at := time.Now().Add(-500 * 24 * time.Hour).UTC().Truncate(time.Second)
	for i := 0; i < 5; i++ {
		seedViolationRow(t, db, at)
	}
	restore := useArchivePolicy(t, db, "violation_logs", 180, 180, true)
	t.Cleanup(restore)

	dir := t.TempDir()
	engine, err := storage.NewLocalStorage(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewLogArchiveWorker(db, localResolver{id: uuid.New(), engine: engine})
	if err != nil {
		t.Fatal(err)
	}
	w.maxRows = 3

	if err := w.archiveTable(ctx, "violation_logs"); err == nil {
		t.Fatal("同一时间戳行数超过 maxRows 时必须报错，不得继续删除")
	}
	if remaining := countViolations(t, db); remaining != 5 {
		t.Fatalf("拒绝归档时数据必须原样保留，剩余 %d 行", remaining)
	}
	var jobs int64
	if err := db.Table("log_archive_jobs").Where("status = ?", "purged").Count(&jobs).Error; err != nil {
		t.Fatal(err)
	}
	if jobs != 0 {
		t.Fatalf("不得产生 purged 台账，实际 %d 条", jobs)
	}
}
