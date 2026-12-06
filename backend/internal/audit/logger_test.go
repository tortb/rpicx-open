package audit

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

func TestLoggerStoresAppendOnlyEntry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, actor_id TEXT, action TEXT NOT NULL, resource TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT, before JSON, after JSON, metadata JSON, actor_role TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', status_code INTEGER NOT NULL DEFAULT 0, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	// 统一日志体系会把一条审计记录按动作分流到分表，非 admin.* 动作进 user_action_logs
	if err := db.Exec(`CREATE TABLE user_action_logs (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, action TEXT NOT NULL, ip_address TEXT, user_agent TEXT, detail JSON, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	logger, err := NewLogger(db)
	if err != nil {
		t.Fatal(err)
	}
	actor := uuid.New()
	if err := logger.Log(context.Background(), Entry{ActorID: &actor, Action: "auth.login", Resource: "user", Metadata: map[string]string{"result": "success"}}); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&model.AuditLog{}).Count(&count)
	if count != 1 {
		t.Fatalf("count=%d", count)
	}
	var mirrored int64
	db.Model(&model.UserActionLog{}).Where("user_id = ? AND action = ?", actor, "auth.login").Count(&mirrored)
	if mirrored != 1 {
		t.Fatalf("user_action_logs mirror count=%d", mirrored)
	}
	var entry model.AuditLog
	db.First(&entry)
	if entry.Action != "auth.login" || string(entry.Metadata) == "{}" {
		t.Fatalf("entry=%+v", entry)
	}
}
func TestLoggerRequiresAction(t *testing.T) {
	db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	logger, _ := NewLogger(db)
	if err := logger.Log(context.Background(), Entry{}); err != ErrInvalidAuditAction {
		t.Fatalf("err=%v", err)
	}
}

func TestLoggerRoutesByActorRole(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, actor_id TEXT, action TEXT NOT NULL, resource TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT, before JSON, after JSON, metadata JSON, actor_role TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', status_code INTEGER NOT NULL DEFAULT 0, created_at DATETIME)`,
		`CREATE TABLE user_action_logs (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, action TEXT NOT NULL, ip_address TEXT, user_agent TEXT, detail JSON, created_at DATETIME)`,
		`CREATE TABLE admin_access_logs (id TEXT PRIMARY KEY, admin_id TEXT NOT NULL, action TEXT NOT NULL, target_type TEXT, target_id TEXT, ip_address TEXT, detail JSON, created_at DATETIME)`,
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	logger, err := NewLogger(db)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[uuid.UUID]string{uuid.New(): "super_admin", uuid.New(): ""}
	var adminActor, normalActor uuid.UUID
	for id, role := range roles {
		if role == "super_admin" {
			adminActor = id
		} else {
			normalActor = id
		}
	}
	logger.SetRoleResolver(func(_ context.Context, id uuid.UUID) (string, error) { return roles[id], nil })

	// 动作名不带 admin. 前缀，必须靠操作者角色区分可见范围
	for _, actor := range []uuid.UUID{adminActor, normalActor} {
		if err := logger.Log(context.Background(), Entry{ActorID: &actor, Action: "storage_config.update", Resource: "storage_config"}); err != nil {
			t.Fatal(err)
		}
	}
	var adminRows, userRows int64
	db.Model(&model.AdminAccessLog{}).Where("admin_id = ?", adminActor).Count(&adminRows)
	db.Model(&model.UserActionLog{}).Where("user_id = ?", normalActor).Count(&userRows)
	if adminRows != 1 || userRows != 1 {
		t.Fatalf("adminRows=%d userRows=%d", adminRows, userRows)
	}
	var leaked int64
	db.Model(&model.UserActionLog{}).Where("user_id = ?", adminActor).Count(&leaked)
	if leaked != 0 {
		t.Fatalf("管理员后台动作泄漏到用户操作历史: %d 条", leaked)
	}
	var mirror int64
	db.Model(&model.AuditLog{}).Count(&mirror)
	if mirror != 2 {
		t.Fatalf("audit_logs=%d want 2", mirror)
	}
}

func TestAdminPersonalActionsStayUserVisible(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE audit_logs (id TEXT PRIMARY KEY, actor_id TEXT, action TEXT NOT NULL, resource TEXT, resource_id TEXT, ip_address TEXT, user_agent TEXT, before JSON, after JSON, metadata JSON, actor_role TEXT NOT NULL DEFAULT '', request_id TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', status_code INTEGER NOT NULL DEFAULT 0, created_at DATETIME)`,
		`CREATE TABLE user_action_logs (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, action TEXT NOT NULL, ip_address TEXT, user_agent TEXT, detail JSON, created_at DATETIME)`,
		`CREATE TABLE admin_access_logs (id TEXT PRIMARY KEY, admin_id TEXT NOT NULL, action TEXT NOT NULL, target_type TEXT, target_id TEXT, ip_address TEXT, detail JSON, created_at DATETIME)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	logger, err := NewLogger(db)
	if err != nil {
		t.Fatal(err)
	}
	admin := uuid.New()
	logger.SetRoleResolver(func(_ context.Context, id uuid.UUID) (string, error) {
		if id == admin {
			return "super_admin", nil
		}
		return "", nil
	})
	// 管理员登录/改密属于他本人的账号安全事件，必须留在用户操作历史
	for _, action := range []string{"auth.login", "auth.password.change"} {
		if err := logger.Log(context.Background(), Entry{ActorID: &admin, Action: action, Resource: "user"}); err != nil {
			t.Fatal(err)
		}
	}
	var personal, adminRows int64
	db.Model(&model.UserActionLog{}).Where("user_id = ?", admin).Count(&personal)
	db.Model(&model.AdminAccessLog{}).Where("admin_id = ?", admin).Count(&adminRows)
	if personal != 2 || adminRows != 0 {
		t.Fatalf("personal=%d adminRows=%d want 2/0", personal, adminRows)
	}
}
