package audit

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

func newHubRetryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, actor_id TEXT, action TEXT NOT NULL, resource TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT, before JSON, after JSON, metadata JSON, actor_role TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', status_code INTEGER NOT NULL DEFAULT 0, created_at DATETIME)`,
		`CREATE TABLE user_action_logs (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, action TEXT NOT NULL, ip_address TEXT, user_agent TEXT, detail JSON, created_at DATETIME)`,
		`CREATE TABLE admin_access_logs (id TEXT PRIMARY KEY, admin_id TEXT NOT NULL, action TEXT NOT NULL, target_type TEXT, target_id TEXT, ip_address TEXT, detail JSON, created_at DATETIME)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	return db
}

func submitOne(t *testing.T, hub *Hub, action string) {
	t.Helper()
	actor := uuid.New()
	if ok := hub.Submit(&model.AuditLog{ID: uuid.New(), ActorID: &actor, Action: action, Resource: "spec09"}); !ok {
		t.Fatal("submit rejected")
	}
}

// S-38 回归：审计日志是取证数据，单次瞬时落库失败不能整批消失。
// 原实现一次 Create 失败即把整批计入 failed 丢弃；现在有限退避重试后再判定。
func TestHubRetriesTransientBatchFailure(t *testing.T) {
	db := newHubRetryDB(t)
	var creates int32
	if err := db.Callback().Create().Before("gorm:create").Register("spec09_fail_first", func(tx *gorm.DB) {
		if atomic.AddInt32(&creates, 1) == 1 {
			tx.AddError(errors.New("transient serialization failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}

	hub := NewHub(db, HubConfig{BufferSize: 16, BatchSize: 1, FlushInterval: time.Hour})
	submitOne(t, hub, "spec09.retry")
	hub.Close()

	stats := hub.Stats()
	if stats.Failed != 0 {
		t.Fatalf("首次瞬态失败应被重试吸收，failed=%d（creates=%d）", stats.Failed, creates)
	}
	if stats.Written < 1 {
		t.Fatalf("重试后必须落库，written=%d", stats.Written)
	}
	var rows int64
	if err := db.Table("audit_logs").Count(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("audit_logs 应有 1 行，实际 %d", rows)
	}
}

// S-38 的另一面：持续失败必须可观测（failed 计数），且不能阻塞后续批次；
// 数据库恢复后流水线继续工作。
func TestHubCountsPersistentFailureAndRecovers(t *testing.T) {
	db := newHubRetryDB(t)
	var down atomic.Bool
	down.Store(true)
	if err := db.Callback().Create().Before("gorm:create").Register("spec09_fail_all", func(tx *gorm.DB) {
		if down.Load() {
			tx.AddError(errors.New("database is down"))
		}
	}); err != nil {
		t.Fatal(err)
	}

	hub := NewHub(db, HubConfig{BufferSize: 16, BatchSize: 1, FlushInterval: time.Hour})
	submitOne(t, hub, "spec09.down")
	hub.Close()
	if stats := hub.Stats(); stats.Failed == 0 || stats.Written != 0 {
		t.Fatalf("持续失败必须计数且不落库，实际 %+v", stats)
	}

	down.Store(false)
	hub2 := NewHub(db, HubConfig{BufferSize: 16, BatchSize: 1, FlushInterval: time.Hour})
	submitOne(t, hub2, "spec09.recovered")
	hub2.Close()
	if stats := hub2.Stats(); stats.Written == 0 || stats.Failed != 0 {
		t.Fatalf("恢复后应继续落库，实际 %+v", stats)
	}
}
