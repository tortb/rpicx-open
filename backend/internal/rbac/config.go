package rbac

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

func (s *Service) ListRoles(ctx context.Context) ([]model.Role, error) {
	var roles []model.Role
	err := s.db.WithContext(ctx).Order("name").Find(&roles).Error
	return roles, err
}
func (s *Service) ListPermissions(ctx context.Context) ([]model.Permission, error) {
	var items []model.Permission
	err := s.db.WithContext(ctx).Order("resource, action").Find(&items).Error
	return items, err
}
func (s *Service) CreateRole(ctx context.Context, name, description string) (*model.Role, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("role name is required")
	}
	role := &model.Role{ID: uuid.New(), Name: name, Description: strings.TrimSpace(description)}
	if err := s.db.WithContext(ctx).Create(role).Error; err != nil {
		return nil, err
	}
	return role, nil
}
func (s *Service) AssignPermission(ctx context.Context, roleID, permissionID uuid.UUID) error {
	if roleID == uuid.Nil || permissionID == uuid.Nil {
		return errors.New("role and permission are required")
	}
	return s.db.WithContext(ctx).Where("role_id = ? AND permission_id = ?", roleID, permissionID).FirstOrCreate(&model.RolePermission{RoleID: roleID, PermissionID: permissionID}).Error
}
func (s *Service) DeleteRole(ctx context.Context, roleID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role model.Role
		if err := tx.First(&role, "id = ?", roleID).Error; err != nil {
			return err
		}
		if role.Name == "user" || role.Name == "admin" || role.Name == "super_admin" {
			return errors.New("built-in role cannot be deleted")
		}
		if role.Name == "super_admin" {
			var count int64
			if err := tx.Model(&model.UserRole{}).Where("role_id = ?", roleID).Count(&count).Error; err != nil {
				return err
			}
			if count <= 1 {
				return errors.New("last super_admin cannot be removed")
			}
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		return tx.Delete(&role).Error
	})
}
func (s *Service) DeletePermission(ctx context.Context, permissionID uuid.UUID) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var permission model.Permission
		if err := tx.First(&permission, "id = ?", permissionID).Error; err != nil {
			return err
		}
		if permission.Resource == "phash_blacklist" || permission.Resource == "user" || permission.Resource == "rbac" {
			return errors.New("built-in permission cannot be deleted")
		}
		if err := tx.Where("permission_id = ?", permissionID).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&permission).Error
	})
}

func (s *Service) AssignUserRole(ctx context.Context, userID, roleID uuid.UUID) error {
	if userID == uuid.Nil || roleID == uuid.Nil {
		return errors.New("user and role are required")
	}
	return s.db.WithContext(ctx).Where("user_id = ? AND role_id = ?", userID, roleID).FirstOrCreate(&model.UserRole{UserID: userID, RoleID: roleID}).Error
}
func (s *Service) RemoveUserRole(ctx context.Context, userID, roleID uuid.UUID) error {
	result := s.db.WithContext(ctx).Where("user_id = ? AND role_id = ?", userID, roleID).Delete(&model.UserRole{})
	return result.Error
}
