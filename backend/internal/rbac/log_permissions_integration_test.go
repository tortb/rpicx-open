package rbac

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
)

// 统一日志的查询权限必须播种给内置 admin / super_admin，
// 否则 /api/v1/admin/logs/* 会对所有管理员返回 403。
func TestLogPermissionsSeededToAdminRoles(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	service, err := NewService(db)
	if err != nil {
		t.Fatalf("new rbac service: %v", err)
	}
	if err := service.EnsureDefaultUserPermissions(ctx); err != nil {
		t.Fatalf("ensure permissions: %v", err)
	}
	for _, action := range []string{"read", "write"} {
		granted, err := service.HasPermission(ctx, seedAdminID(t, db), "log", action)
		if err != nil {
			t.Fatalf("has permission: %v", err)
		}
		if !granted {
			t.Fatalf("admin role lacks log:%s after seeding", action)
		}
	}
}

func seedAdminID(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	var userID uuid.UUID
	err := db.Table("user_roles ur").
		Joins("JOIN roles r ON r.id = ur.role_id").
		Where("r.name IN ?", []string{"admin", "super_admin"}).
		Select("ur.user_id").Limit(1).Scan(&userID).Error
	if err != nil {
		t.Skipf("no admin user bound to a role: %v", err)
	}
	if userID == uuid.Nil {
		t.Skip("no admin user in database")
	}
	var role model.Role
	if err := db.Where("name = ?", "super_admin").First(&role).Error; err != nil {
		t.Skipf("super_admin role missing: %v", err)
	}
	return userID
}
