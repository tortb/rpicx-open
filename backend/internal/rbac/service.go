package rbac

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var ErrPermissionDenied = errors.New("permission denied")

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) (*Service, error) {
	if db == nil {
		return nil, errors.New("RBAC database is required")
	}
	return &Service{db: db}, nil
}
func (s *Service) HasPermission(ctx context.Context, userID uuid.UUID, resource, action string) (bool, error) {
	if userID == uuid.Nil || strings.TrimSpace(resource) == "" || strings.TrimSpace(action) == "" {
		return false, nil
	}
	var count int64
	err := s.db.WithContext(ctx).Table("user_roles ur").Joins("JOIN roles r ON r.id = ur.role_id").Joins("JOIN role_permissions rp ON rp.role_id = r.id").Joins("JOIN permissions p ON p.id = rp.permission_id").Where("ur.user_id = ? AND p.resource = ? AND p.action = ?", userID, resource, action).Count(&count).Error
	return count > 0, err
}

// EnsureDefaultUserPermissions 幂等地补齐「用户管理」操作所需的后端权限，并
// 绑定到内置 admin / super_admin 角色。后端 /api/v1/admin/users/{id}/{action}
// 按 action 校验 user:{action} 权限，前端与后端操作名不一致或权限缺失时
// 会表现为 403 permission denied。
func (s *Service) EnsureDefaultUserPermissions(ctx context.Context) error {
	perms := []struct{ resource, action, desc string }{
		{"user", "email", "修改邮箱"},
		{"user", "storage-quota", "设置存储配额"},
		{"user", "force-password-reset", "强制重置密码"},
		{"user", "deactivate/approve", "批准注销"},
		{"user", "deactivate/reject", "拒绝注销"},
		{"log", "read", "查询统一审计日志"},
		{"log", "write", "调整日志保留策略"},
	}
	for _, p := range perms {
		var perm model.Permission
		err := s.db.WithContext(ctx).Where("resource = ? AND action = ?", p.resource, p.action).First(&perm).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			perm = model.Permission{ID: uuid.New(), Resource: p.resource, Action: p.action, Description: p.desc}
			if createErr := s.db.WithContext(ctx).Create(&perm).Error; createErr != nil {
				return createErr
			}
		} else if err != nil {
			return err
		}
		for _, roleName := range []string{"admin", "super_admin"} {
			var role model.Role
			if roleErr := s.db.WithContext(ctx).Where("name = ?", roleName).First(&role).Error; roleErr != nil {
				continue // 内置角色未初始化时跳过，启动种子阶段再补
			}
			if bindErr := s.AssignPermission(ctx, role.ID, perm.ID); bindErr != nil {
				return bindErr
			}
		}
	}
	return nil
}
func (s *Service) Role(userID uuid.UUID) (string, error) {
	var role string
	err := s.db.Raw("SELECT r.name FROM roles r JOIN user_roles ur ON ur.role_id = r.id WHERE ur.user_id = ? ORDER BY r.name LIMIT 1", userID).Scan(&role).Error
	return role, err
}
func (s *Service) Enabled(userID uuid.UUID) (bool, error) {
	var count int64
	err := s.db.Model(&model.MFAFactor{}).Where("user_id = ? AND enabled = true", userID).Count(&count).Error
	return count > 0, err
}
