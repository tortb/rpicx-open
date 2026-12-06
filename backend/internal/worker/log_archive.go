package worker

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"reflect"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

// LogStorageResolver 只用默认存储引擎：备份复用现有 OSS/本地实现，不接入新存储。
type LogStorageResolver interface {
	Default(ctx context.Context) (uuid.UUID, storage.StorageEngine, error)
}

// LogArchiveWorker 按 log_retention_policies 增量备份过期日志到对象存储，
// 校验通过后才从主库删除，最后按 backup_days 清理备份对象本身。
type LogArchiveWorker struct {
	db       *gorm.DB
	resolver LogStorageResolver
	maxRows  int
	window   time.Duration
}

const archiveBatchRows = 20000

// logArchiveTables 白名单，避免表名拼接带来的注入面。
var logArchiveTables = []string{
	"violation_logs", "user_action_logs", "api_access_logs", "admin_access_logs", "audit_logs",
	"waf_block_logs",
}

func NewLogArchiveWorker(db *gorm.DB, resolver LogStorageResolver) (*LogArchiveWorker, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &LogArchiveWorker{db: db, resolver: resolver, maxRows: archiveBatchRows, window: 24 * time.Hour}, nil
}

func (w *LogArchiveWorker) Run(ctx context.Context) error {
	if w.resolver == nil {
		return errors.New("log archive requires a storage resolver")
	}
	var firstErr error
	for _, table := range logArchiveTables {
		if err := w.archiveTable(ctx, table); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			log.Printf("log archive: %s failed: %s", table, err)
		}
	}
	if err := w.pruneExpiredBackups(ctx); err != nil {
		log.Printf("log archive: prune failed: %s", err)
	}
	return firstErr
}

func (w *LogArchiveWorker) archiveTable(ctx context.Context, table string) error {
	var policy model.LogRetentionPolicy
	err := w.db.WithContext(ctx).Where("log_table = ?", table).First(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil // 未配置保留策略的表不自动清理
	}
	if err != nil {
		return err
	}
	if !policy.ArchiveEnabled {
		return nil
	}
	cutoff := time.Now().Add(-time.Duration(policy.OnlineDays) * 24 * time.Hour)
	cursor, err := w.cursor(ctx, table, cutoff)
	if err != nil {
		return err
	}
	if cursor.IsZero() || !cursor.Before(cutoff) {
		return nil
	}
	end := cursor.Add(w.window)
	if end.After(cutoff) {
		end = cutoff
	}
	// S-39：导出用 Limit(maxRows)，删除却按整个窗口 —— 窗口内行数超限时，
	// 未被导出的审计日志会被 DELETE 直接销毁（外部可触发：制造大量请求把一个窗口撑爆）。
	// 先把窗口收缩到「能完整导出」的边界，导出与删除从此共用同一个区间。
	end, err = w.shrinkWindow(ctx, table, cursor, end)
	if err != nil {
		return err
	}
	configID, engine, err := w.resolver.Default(ctx)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("audit-logs/%s/%s.jsonl.gz", table, periodPath(cursor, end))
	job := model.LogArchiveJob{
		ID: uuid.New(), LogTable: table, PeriodStart: cursor, PeriodEnd: end,
		ObjectKey: key, StorageConfigID: &configID, Status: "pending",
	}
	if err := w.db.WithContext(ctx).Create(&job).Error; err != nil {
		return err
	}
	rows, size, sum, err := w.upload(ctx, engine, key, table, cursor, end)
	if err != nil {
		w.markFailed(ctx, &job, err)
		return err
	}
	// 删除前复核：窗口内的实际行数必须等于已导出行数。不一致说明导出仍被截断，
	// 此时宁可让数据留在库里，也绝不销毁「备份里没有」的取证记录。
	if total, countErr := w.countRows(ctx, table, cursor, end); countErr != nil {
		w.markFailed(ctx, &job, countErr)
		return countErr
	} else if total != int64(rows) {
		mismatch := fmt.Errorf("log archive: %s window [%s,%s) holds %d rows but %d were exported; refusing to delete",
			table, cursor.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), total, rows)
		w.markFailed(ctx, &job, mismatch)
		return mismatch
	}
	w.db.WithContext(ctx).Model(&job).Updates(map[string]interface{}{
		"row_count": rows, "size_bytes": size, "sha256": sum, "status": "uploaded", "updated_at": time.Now(),
	})
	// 删除前校验：重新下载备份比对 sha256，确保「已备份」不是假设
	if err := w.verify(ctx, engine, key, sum); err != nil {
		w.markFailed(ctx, &job, err)
		return err
	}
	w.db.WithContext(ctx).Model(&job).Update("status", "verified")
	ident, err := archiveTableIdent(table)
	if err != nil {
		w.markFailed(ctx, &job, err)
		return err
	}
	deleted := w.db.WithContext(ctx).Exec("DELETE FROM "+ident+" WHERE created_at >= ? AND created_at < ?", cursor, end)
	if deleted.Error != nil {
		w.markFailed(ctx, &job, deleted.Error)
		return deleted.Error
	}
	if err := w.db.WithContext(ctx).Model(&job).Update("status", "purged").Error; err != nil {
		return err
	}
	log.Printf("log archive: %s purged %d rows [%s,%s) backup=%s", table, rows,
		cursor.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), key)
	return nil
}

// countRows 统计窗口 [start,end) 内的行数，用于校验「导出与删除作用在同一个完整区间」。
func (w *LogArchiveWorker) countRows(ctx context.Context, table string, start, end time.Time) (int64, error) {
	ident, err := archiveTableIdent(table)
	if err != nil {
		return 0, err
	}
	var total int64
	err = w.db.WithContext(ctx).Table(ident).
		Where("created_at >= ? AND created_at < ?", start, end).Count(&total).Error
	return total, err
}

// shrinkWindow 把窗口终点收缩到「maxRows 能完整导出」的边界：取窗口内第 maxRows 行的
// created_at 作为新终点，只保留严格更早的行（同一时刻未导出的剩余行留给下一轮）。
// 不做这一步，Limit(maxRows) 之后的 DELETE 会把没进备份的审计日志直接删掉。
func (w *LogArchiveWorker) shrinkWindow(ctx context.Context, table string, start, end time.Time) (time.Time, error) {
	total, err := w.countRows(ctx, table, start, end)
	if err != nil {
		return end, err
	}
	if total <= int64(w.maxRows) {
		return end, nil
	}
	ident, err := archiveTableIdent(table)
	if err != nil {
		return end, err
	}
	var stamps []time.Time
	if err := w.db.WithContext(ctx).Table(ident).
		Where("created_at >= ? AND created_at < ?", start, end).
		Order("created_at asc").Offset(w.maxRows-1).Limit(1).
		Pluck("created_at", &stamps).Error; err != nil {
		return end, err
	}
	if len(stamps) == 0 {
		return end, fmt.Errorf("log archive: cannot locate export boundary for %s (%d rows, max %d)", table, total, w.maxRows)
	}
	boundary := stamps[0]
	fit, err := w.countRows(ctx, table, start, boundary)
	if err != nil {
		return end, err
	}
	if fit == 0 {
		// 单一时间戳上的行数就超过 maxRows：任何删除都会销毁未导出的行，只能停下并报出来。
		return end, fmt.Errorf("log archive: %s has more than %d rows sharing timestamp %s; refusing to delete un-exported rows",
			table, w.maxRows, boundary.UTC().Format(time.RFC3339Nano))
	}
	return boundary, nil
}

// cursor 沿用上次归档终点；首次运行取表内最早一条（走 created_at 索引，不全表扫）。
func (w *LogArchiveWorker) cursor(ctx context.Context, table string, cutoff time.Time) (time.Time, error) {
	// MAX() 在空表返回 NULL，必须用指针接住，否则游标会退化成 1970 年
	var res struct{ MaxEnd *time.Time }
	err := w.db.WithContext(ctx).Model(&model.LogArchiveJob{}).
		Where("log_table = ? AND status IN ?", table, []string{"verified", "purged", "pruned"}).
		Select("MAX(period_end) AS max_end").Scan(&res).Error
	if err != nil {
		return time.Time{}, err
	}
	if res.MaxEnd != nil && !res.MaxEnd.IsZero() {
		return *res.MaxEnd, nil
	}
	var oldest time.Time
	err = w.db.WithContext(ctx).Table(table).Select("created_at").Order("created_at asc").Limit(1).Scan(&oldest).Error
	if err != nil {
		return time.Time{}, err
	}
	if oldest.IsZero() || oldest.After(cutoff) {
		return time.Time{}, nil
	}
	return oldest, nil
}

func (w *LogArchiveWorker) upload(ctx context.Context, engine storage.StorageEngine, key, table string, start, end time.Time) (int, int64, string, error) {
	tmp, err := os.CreateTemp("", "log-archive-*.jsonl.gz")
	if err != nil {
		return 0, 0, "", err
	}
	defer os.Remove(tmp.Name())
	hasher := sha256.New()
	buffered := bufio.NewWriter(io.MultiWriter(tmp, hasher))
	gz := gzip.NewWriter(buffered)
	rows, err := w.writeTable(ctx, gz, table, start, end)
	if err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	if err := gz.Close(); err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	if err := buffered.Flush(); err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	info, err := tmp.Stat()
	if err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	if err := engine.Upload(ctx, key, tmp, storage.ObjectMetadata{ContentType: "application/gzip", Size: info.Size()}); err != nil {
		tmp.Close()
		return 0, 0, "", err
	}
	tmp.Close()
	return rows, info.Size(), hex.EncodeToString(hasher.Sum(nil)), nil
}

// writeTable 用类型化模型导出，jsonb 保持原样而不是 base64。
func (w *LogArchiveWorker) writeTable(ctx context.Context, out *gzip.Writer, table string, start, end time.Time) (int, error) {
	limit := func(dest interface{}) error {
		return w.db.WithContext(ctx).Table(table).
			Where("created_at >= ? AND created_at < ?", start, end).
			Order("created_at asc").Limit(w.maxRows).Find(dest).Error
	}
	switch table {
	case "violation_logs":
		var rows []model.ViolationLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	case "user_action_logs":
		var rows []model.UserActionLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	case "api_access_logs":
		var rows []model.ApiAccessLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	case "admin_access_logs":
		var rows []model.AdminAccessLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	case "waf_block_logs":
		var rows []model.WafBlockLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	case "audit_logs":
		var rows []model.AuditLog
		if err := limit(&rows); err != nil {
			return 0, err
		}
		return writeJSONL(out, rows)
	default:
		return 0, fmt.Errorf("unsupported log table %q", table)
	}
}

func writeJSONL(out *gzip.Writer, rows interface{}) (int, error) {
	rv := reflect.ValueOf(rows)
	if rv.Kind() != reflect.Slice {
		return 0, fmt.Errorf("writeJSONL expects a slice, got %s", rv.Kind())
	}
	enc := json.NewEncoder(out)
	for i := 0; i < rv.Len(); i++ {
		if err := enc.Encode(rv.Index(i).Interface()); err != nil {
			return i, err
		}
	}
	return rv.Len(), nil
}

func (w *LogArchiveWorker) verify(ctx context.Context, engine storage.StorageEngine, key, want string) error {
	reader, err := engine.Download(ctx, key)
	if err != nil {
		return err
	}
	defer reader.Close()
	hasher := sha256.New()
	// 哈希比对的是上传的压缩字节流；同时解压一遍确认归档可读
	tee := io.TeeReader(reader, hasher)
	gz, err := gzip.NewReader(tee)
	if err != nil {
		return err
	}
	defer gz.Close()
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return err
	}
	if got := hex.EncodeToString(hasher.Sum(nil)); got != want {
		return fmt.Errorf("backup checksum mismatch for %s", key)
	}
	return nil
}

// pruneExpiredBackups 清理超过 backup_days 的备份对象，备份自身也要有保留期限。
func (w *LogArchiveWorker) pruneExpiredBackups(ctx context.Context) error {
	var policies []model.LogRetentionPolicy
	if err := w.db.WithContext(ctx).Find(&policies).Error; err != nil {
		return err
	}
	backupDays := map[string]int{}
	for _, p := range policies {
		backupDays[p.LogTable] = p.BackupDays
	}
	var jobs []model.LogArchiveJob
	if err := w.db.WithContext(ctx).Where("status = ?", "purged").Find(&jobs).Error; err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	_, engine, err := w.resolver.Default(ctx)
	if err != nil {
		return err
	}
	for i := range jobs {
		job := jobs[i]
		days, ok := backupDays[job.LogTable]
		if !ok || job.PeriodEnd.After(time.Now().Add(-time.Duration(days)*24*time.Hour)) {
			continue
		}
		if err := engine.Delete(ctx, job.ObjectKey); err != nil {
			log.Printf("log archive: prune %s failed: %s", job.ObjectKey, err)
			continue
		}
		w.db.WithContext(ctx).Model(&model.LogArchiveJob{}).Where("id = ?", job.ID).Update("status", "pruned")
	}
	return nil
}

func (w *LogArchiveWorker) markFailed(ctx context.Context, job *model.LogArchiveJob, cause error) {
	msg := cause.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	w.db.WithContext(ctx).Model(&model.LogArchiveJob{}).Where("id = ?", job.ID).Updates(map[string]interface{}{
		"status": "failed", "error": msg, "updated_at": time.Now(),
	})
}

// archiveTableIdent 只接受白名单内的表名：GORM 的 Exec 不解析 ?? 占位符，
// 这里用显式校验代替字符串插值，杜绝注入面。
func archiveTableIdent(table string) (string, error) {
	for _, name := range logArchiveTables {
		if name == table {
			return table, nil
		}
	}
	return "", fmt.Errorf("table %q is not archivable", table)
}

func periodPath(start, end time.Time) string {
	return fmt.Sprintf("%s/%02d/%02d/%s-%s",
		start.UTC().Format("2006"), start.UTC().Month(), start.UTC().Day(),
		start.UTC().Format("20060102T150405"), end.UTC().Format("20060102T150405"))
}
