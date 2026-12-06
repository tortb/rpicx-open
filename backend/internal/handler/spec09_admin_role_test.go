package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/middleware"
)

// newAdminUsersHandlerForRoleTest 建一张最小 users 表。
// 模型默认值含 Postgres 的 gen_random_uuid()/inet，sqlite 上 AutoMigrate 会生成非法 DDL，
// 因此沿用本仓库既有测试约定用原生 DDL 建表（GetDetail 走 SELECT *，缺列不影响扫描）。
func newAdminUsersHandlerForRoleTest(t *testing.T) (*AdminUsersHandler, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ddl := `CREATE TABLE users (id BLOB PRIMARY KEY, email TEXT, nickname TEXT NOT NULL DEFAULT '', ` +
		`password_hash TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT 'user', ` +
		`banned_at DATETIME, token_version INTEGER NOT NULL DEFAULT 0, ` +
		`created_at DATETIME, updated_at DATETIME, deleted_at DATETIME)`
	if err := db.Exec(ddl).Error; err != nil {
		t.Fatalf("ddl: %v", err)
	}
	svc, err := admin.NewUserService(db)
	if err != nil {
		t.Fatal(err)
	}
	return NewAdminUsersHandler(svc), db
}

func seedUserRole(t *testing.T, db *gorm.DB, id uuid.UUID, role string) {
	t.Helper()
	if err := db.Exec("INSERT INTO users (id, role) VALUES (?, ?)", id, role).Error; err != nil {
		t.Fatal(err)
	}
}

// F1 回归：admin 不得把自己或他人提升为 super_admin（提权链）。
// 原缺陷：ensureCanManage 对 actorID == targetID 无条件放行，且只比较目标「当前」角色，
// 因此持有 user:role 的 admin 可通过 POST /admin/users/{自己}/role {"role":"super_admin"} 全权化。
func TestEnsureCanChangeRoleBlocksPrivilegeEscalation(t *testing.T) {
	h, db := newAdminUsersHandlerForRoleTest(t)
	superID, adminID, userID := uuid.New(), uuid.New(), uuid.New()
	seedUserRole(t, db, superID, "super_admin")
	seedUserRole(t, db, adminID, "admin")
	seedUserRole(t, db, userID, "user")

	reqAs := func(actor uuid.UUID) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/x/role", nil)
		return r.WithContext(context.WithValue(r.Context(), middleware.UserIDContextKey, actor))
	}

	cases := []struct {
		name      string
		actor     uuid.UUID
		target    uuid.UUID
		newRole   string
		wantAllow bool
	}{
		{"admin 自升 super_admin 必须拒绝", adminID, adminID, "super_admin", false},
		{"admin 把普通用户造成 super_admin 必须拒绝", adminID, userID, "super_admin", false},
		{"admin 降级自己必须拒绝", adminID, adminID, "user", false},
		{"super_admin 变更自己角色同样拒绝", superID, superID, "super_admin", false},
		{"super_admin 授予他人 super_admin 允许", superID, userID, "super_admin", true},
		{"super_admin 降级 admin 允许", superID, adminID, "user", true},
		{"admin 降级普通用户允许", adminID, userID, "user", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := h.ensureCanChangeRole(reqAs(tc.actor), tc.target, tc.newRole)
			if tc.wantAllow && got != nil {
				t.Fatalf("合法操作被拒绝：%v", got)
			}
			if !tc.wantAllow && got == nil {
				t.Fatal("提权/自我变更未被拒绝（F1 回归失败）")
			}
		})
	}
}

// F1 对照回归：ensureCanManage 仍允许管理员对自己执行非角色类操作（如 logout），
// 修复只收窄「角色变更」这一动作，不改变既有行为。
func TestEnsureCanManageStillAllowsSelfNonRoleActions(t *testing.T) {
	h, db := newAdminUsersHandlerForRoleTest(t)
	adminID := uuid.New()
	seedUserRole(t, db, adminID, "admin")

	r := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/x/logout", nil)
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserIDContextKey, adminID))
	if err := h.ensureCanManage(r, adminID); err != nil {
		t.Fatalf("管理员对自己执行非角色操作应仍被允许，实际被拒：%v", err)
	}
}

// 对照：跨层级（admin 操作 super_admin）仍必须被拒——原有用意不能被削弱。
func TestEnsureCanManageBlocksHigherRank(t *testing.T) {
	h, db := newAdminUsersHandlerForRoleTest(t)
	superID, adminID := uuid.New(), uuid.New()
	seedUserRole(t, db, superID, "super_admin")
	seedUserRole(t, db, adminID, "admin")

	r := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/x/ban", nil)
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserIDContextKey, adminID))
	if err := h.ensureCanManage(r, superID); err == nil {
		t.Fatal("admin 操作 super_admin 账号必须被拒绝")
	}
}
