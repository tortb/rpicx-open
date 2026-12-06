package worker

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/envload"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// localResolver 用本地磁盘引擎顶替对象存储，验证「备份并校验通过后才清理」这条链路。
type localResolver struct {
	id     uuid.UUID
	engine storage.StorageEngine
}

func (r localResolver) Default(context.Context) (uuid.UUID, storage.StorageEngine, error) {
	return r.id, r.engine, nil
}

func openArchiveDB(t *testing.T) *gorm.DB {
	t.Helper()
	envload.LoadDotEnv(".env", ".env.dev")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Skipf("db handle: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	if !db.Migrator().HasTable(&model.LogArchiveJob{}) {
		t.Skip("migration 0059 not applied")
	}
	return db
}

func TestLogArchiveBacksUpBeforePurging(t *testing.T) {
	db := openArchiveDB(t)
	ctx := context.Background()
	assetID := uuid.New()
	userID := uuid.New()
	old := time.Now().Add(-400 * 24 * time.Hour).UTC().Truncate(time.Second)

	seed := model.ViolationLog{
		ID: uuid.New(), AssetID: &assetID, UserID: &userID,
		ViolationType: "audit_rejected", CreatedAt: old,
	}
	seed.Detail = []byte(`{"reason":"porn"}`)
	if err := db.Create(&seed).Error; err != nil {
		t.Fatalf("seed violation row: %v", err)
	}
	t.Cleanup(func() {
		db.Where("asset_id = ?", assetID).Delete(&model.ViolationLog{})
		db.Where("log_table = ? AND period_start = ?", "violation_logs", old).Delete(&model.LogArchiveJob{})
	})

	restore := useArchivePolicy(t, db, "violation_logs", 180, 180, true)
	t.Cleanup(restore)

	dir := t.TempDir()
	engine, err := storage.NewLocalStorage(dir, "")
	if err != nil {
		t.Fatalf("local engine: %v", err)
	}
	w, err := NewLogArchiveWorker(db, localResolver{id: uuid.New(), engine: engine})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.archiveTable(ctx, "violation_logs"); err != nil {
		t.Fatalf("archive run: %v", err)
	}

	var job model.LogArchiveJob
	if err := db.Where("log_table = ? AND period_start = ?", "violation_logs", old).First(&job).Error; err != nil {
		t.Fatalf("archive job not recorded: %v", err)
	}
	if job.Status != "purged" {
		t.Fatalf("job status=%s want purged (object_key=%s err=%s)", job.Status, job.ObjectKey, job.Error)
	}
	if job.RowCount != 1 || job.SHA256 == "" || job.SizeBytes <= 0 {
		t.Fatalf("job=%+v", job)
	}
	if _, err := os.Stat(dir + "/" + job.ObjectKey); err != nil {
		t.Fatalf("backup object missing: %v", err)
	}
	var remaining int64
	db.Model(&model.ViolationLog{}).Where("asset_id = ?", assetID).Count(&remaining)
	if remaining != 0 {
		t.Fatalf("rows survived after verified backup: %d", remaining)
	}

	// 备份对象本身也要按 backup_days 过期
	if err := db.Model(&model.LogArchiveJob{}).Where("id = ?", job.ID).
		Update("period_end", time.Now().Add(-200*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.pruneExpiredBackups(ctx); err != nil {
		t.Fatalf("prune: %v", err)
	}
	var pruned model.LogArchiveJob
	if err := db.First(&pruned, "id = ?", job.ID).Error; err != nil {
		t.Fatal(err)
	}
	if pruned.Status != "pruned" {
		t.Fatalf("pruned status=%s want pruned", pruned.Status)
	}
	if _, err := os.Stat(dir + "/" + job.ObjectKey); !os.IsNotExist(err) {
		t.Fatal("expired backup object was not deleted")
	}
}

func TestLogArchiveSkipsWhenPolicyDisabled(t *testing.T) {
	db := openArchiveDB(t)
	assetID := uuid.New()
	old := time.Now().Add(-500 * 24 * time.Hour).UTC().Truncate(time.Second)
	row := model.ViolationLog{ID: uuid.New(), AssetID: &assetID, ViolationType: "reported", CreatedAt: old}
	row.Detail = []byte(`{}`)
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("asset_id = ?", assetID).Delete(&model.ViolationLog{})
		db.Where("log_table = ? AND period_start = ?", "violation_logs", old).Delete(&model.LogArchiveJob{})
	})
	restore := useArchivePolicy(t, db, "violation_logs", 180, 180, false)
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
	if err := w.archiveTable(context.Background(), "violation_logs"); err != nil {
		t.Fatalf("disabled policy must not error: %v", err)
	}
	var remaining int64
	db.Model(&model.ViolationLog{}).Where("asset_id = ?", assetID).Count(&remaining)
	if remaining != 1 {
		t.Fatalf("archive disabled but rows were removed: %d", remaining)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("archive disabled but objects written: %d", len(entries))
	}
}

// useArchivePolicy 覆盖共享测试库里的保留策略并在测试结束后还原原值。
func useArchivePolicy(t *testing.T, db *gorm.DB, table string, onlineDays, backupDays int, enabled bool) func() {
	t.Helper()
	var original model.LogRetentionPolicy
	restored := db.Where("log_table = ?", table).First(&original).Error == nil
	policy := model.LogRetentionPolicy{LogTable: table, OnlineDays: onlineDays, BackupDays: backupDays, ArchiveEnabled: enabled, UpdatedAt: time.Now()}
	if !restored {
		policy.Note = "integration test"
	} else {
		policy.Note = original.Note
	}
	if err := db.Save(&policy).Error; err != nil {
		t.Fatalf("seed policy: %v", err)
	}
	return func() {
		if restored {
			db.Save(&original)
			return
		}
		db.Where("log_table = ?", table).Delete(&model.LogRetentionPolicy{})
	}
}
