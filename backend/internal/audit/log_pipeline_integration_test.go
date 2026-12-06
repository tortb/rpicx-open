package audit

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/envload"
	"github.com/rpicx-open/backend/internal/model"
)

// openAuditDB 用真实 Postgres 验证分表落库；无库或迁移未应用时跳过。
func openAuditDB(t *testing.T) *gorm.DB {
	t.Helper()
	envload.LoadDotEnv(".env", ".env.dev")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("POSTGRES_DSN")
	}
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
	if !db.Migrator().HasTable(&model.ViolationLog{}) || !db.Migrator().HasTable(&model.ApiAccessLog{}) {
		t.Skip("migration 0059 not applied")
	}
	return db
}

func TestHubFansOutUnifiedLogEntries(t *testing.T) {
	db := openAuditDB(t)
	ctx := context.Background()
	// audit_logs.actor_id 外键指向 users，测试必须用真实存在的用户
	// pgx 把 uuid 作为文本返回，必须先按字符串读再解析
	var actorRaw string
	if err := db.Table("users").Select("id::text").Order("created_at asc").Limit(1).Scan(&actorRaw).Error; err != nil {
		t.Fatalf("load seed user: %v", err)
	}
	actor, err := uuid.Parse(strings.TrimSpace(actorRaw))
	if err != nil || actor == uuid.Nil {
		t.Skipf("no usable user row for FK (%q): %v", actorRaw, err)
	}
	owner := uuid.New()
	asset := uuid.New()
	key := uuid.New()
	project := uuid.New()
	// 每次运行用唯一 resource 标记，计数只认本次写入的行
	marker := "itest-" + uuid.New().String()

	hub := NewHub(db, HubConfig{BufferSize: 128, BatchSize: 4, FlushInterval: 50 * time.Millisecond})
	t.Cleanup(func() { hub.Close() })
	logger, err := NewLogger(db, hub)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-time.Minute)

	// 管理员动作 -> admin_access_logs，且密码不得出现在任何 detail
	if err := logger.Log(ctx, Entry{
		ActorID: &actor, Action: "admin.user.ban", Resource: marker, ResourceID: &actor,
		IPAddress: "203.0.113.9", Metadata: map[string]interface{}{"result": "ok", "password": "hunter2-s3cret"},
	}); err != nil {
		t.Fatal(err)
	}
	// 普通用户动作 -> user_action_logs
	if err := logger.Log(ctx, Entry{
		ActorID: &actor, Action: "auth.login", Resource: marker,
		IPAddress: "203.0.113.9", UserAgent: "pytest", Metadata: map[string]interface{}{"method": "password"},
	}); err != nil {
		t.Fatal(err)
	}
	// 审核驳回 -> violation_logs
	if err := logger.Log(ctx, Entry{
		ActorID: &actor, Action: ActionModerationTransition, Resource: marker, ResourceID: &asset,
		Metadata: map[string]interface{}{"result": "rejected", "user_id": owner.String(), "api_token": "leak-me"},
	}); err != nil {
		t.Fatal(err)
	}
	// API Key 调用 -> api_access_logs
	if err := hub.ApiAccess(ctx, ApiAccessEvent{
		APIKeyID: key, ProjectID: project, UserID: owner,
		Endpoint: "/api/v1/projects/" + project.String() + "/assets", Method: "POST",
		StatusCode: 201, LatencyMs: 42, IPAddress: "198.51.100.7",
	}); err != nil {
		t.Fatal(err)
	}
	hub.Close()

	var adminRows []model.AdminAccessLog
	if err := db.Where("admin_id = ? AND created_at >= ?", actor, start).Find(&adminRows).Error; err != nil {
		t.Fatal(err)
	}
	if len(adminRows) != 1 || adminRows[0].Action != "admin.user.ban" || adminRows[0].TargetType != marker {
		t.Fatalf("admin_access_logs rows=%+v", adminRows)
	}
	if strings.Contains(string(adminRows[0].Detail), "hunter2-s3cret") {
		t.Fatalf("password leaked into admin detail: %s", adminRows[0].Detail)
	}

	var userRows []model.UserActionLog
	if err := db.Where("user_id = ? AND action = ? AND created_at >= ? AND detail->>'resource' = ?", actor, "auth.login", start, marker).Find(&userRows).Error; err != nil {
		t.Fatal(err)
	}
	if len(userRows) != 1 {
		t.Fatalf("user_action_logs rows=%d", len(userRows))
	}

	var violationRows []model.ViolationLog
	if err := db.Where("asset_id = ? AND created_at >= ?", asset, start).Find(&violationRows).Error; err != nil {
		t.Fatal(err)
	}
	if len(violationRows) != 1 || violationRows[0].ViolationType != ViolationAuditRejected {
		t.Fatalf("violation_logs rows=%+v", violationRows)
	}
	if violationRows[0].UserID == nil || *violationRows[0].UserID != owner {
		t.Fatalf("violation owner not resolved: %+v", violationRows[0])
	}
	if strings.Contains(string(violationRows[0].Detail), "leak-me") {
		t.Fatalf("token leaked into violation detail: %s", violationRows[0].Detail)
	}

	var apiRows []model.ApiAccessLog
	if err := db.Where("api_key_id = ? AND created_at >= ?", key, start).Find(&apiRows).Error; err != nil {
		t.Fatal(err)
	}
	if len(apiRows) != 1 || apiRows[0].StatusCode != 201 || apiRows[0].LatencyMs != 42 {
		t.Fatalf("api_access_logs rows=%+v", apiRows)
	}

	var auditRows []model.AuditLog
	if err := db.Where("actor_id = ? AND resource = ? AND created_at >= ?", actor, marker, start).Find(&auditRows).Error; err != nil {
		t.Fatal(err)
	}
	if len(auditRows) != 3 {
		t.Fatalf("audit_logs rows=%d want 3", len(auditRows))
	}

	t.Cleanup(func() {
		// 本用例写入的行都落在 [start, now] 窗口内，按窗口清理可覆盖 auth.login 与 moderation.transition
		db.Where("admin_id = ? AND created_at >= ?", actor, start).Delete(&model.AdminAccessLog{})
		db.Where("user_id = ? AND created_at >= ?", actor, start).Delete(&model.UserActionLog{})
		db.Where("asset_id = ?", asset).Delete(&model.ViolationLog{})
		db.Where("api_key_id = ?", key).Delete(&model.ApiAccessLog{})
		db.Where("actor_id = ? AND resource = ?", actor, marker).Delete(&model.AuditLog{})
	})
}

func TestHubDropsInsteadOfBlockingWhenFull(t *testing.T) {
	// 缓冲区满时 Submit 必须立即返回 false，而不是阻塞业务请求
	hub := &Hub{cfg: HubConfig{BufferSize: 1, BatchSize: 1, FlushInterval: time.Hour}, ch: make(chan interface{}, 1)}
	hub.ch <- &model.ApiAccessLog{ID: uuid.New()}
	done := make(chan struct{})
	go func() {
		hub.Submit(&model.ApiAccessLog{ID: uuid.New()})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("Submit blocked on a full buffer")
	}
	if hub.Stats().Dropped != 1 {
		t.Fatalf("dropped=%d want 1", hub.Stats().Dropped)
	}
}
