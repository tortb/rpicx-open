package auth

import (
	"os"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// SeedDevAdmin creates an admin account on startup when running outside of
// production, so manual testing does not require a pre-provisioned user.
//
// It is a no-op when an admin already exists, making it safe
// to call on every boot. The password only has to satisfy the login path; if it
// does not meet the production password policy a warning is printed but the
// account is still created so dev workflows keep working.
//
// Never enable in production: gate this via ENVIRONMENT != "production" or the
// explicit ADMIN_SEED=true opt-in.
func SeedDevAdmin(db *gorm.DB, email, password string) error {
	if db == nil {
		return errNilDB
	}
	email = normalizeEmail(email)
	if !validEmail(email) {
		return errInvalidSeedEmail
	}

	var existing int64
	if err := db.Model(&model.User{}).
		Where("role = ? AND deleted_at IS NULL", "admin").
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil // already seeded
	}

	if err := security.ValidatePassword(password); err != nil {
		os.Stderr.WriteString("warn: dev admin password does not meet production policy (" + err.Error() + "); login still works\n")
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return err
	}
	// 本机种子账号：RegisterIP/LastLoginIP 写 127.0.0.1 是**事实**而不是伪造——
	// 这个账号由进程自身在启动时于本机创建，没有外部请求，来源就是回环地址。
	// 不要把它改成占位值（0.0.0.0）也不要回填任何「看起来像真实用户」的来源 IP，
	// 那等于伪造审计数据；真实用户的来源 IP 一律走 security.ClientIP 逐跳剥离解析。
	user := &model.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: string(hash),
		Nickname:     "Admin",
		Role:         "admin",
		RegisterIP:   "127.0.0.1",
		LastLoginIP:  "127.0.0.1",
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		// 同步 user_roles 表，确保 RBAC 权限检查能查到该用户的角色
		var role model.Role
		if err := tx.Where("name = ?", user.Role).First(&role).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND role_id = ?", user.ID, role.ID).
			FirstOrCreate(&model.UserRole{UserID: user.ID, RoleID: role.ID}).Error
	})
}
