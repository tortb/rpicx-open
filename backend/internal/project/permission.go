package project

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

// ErrNoAccess 用户不是项目成员或角色等级不足。
var ErrNoAccess = errors.New("no access to project")

// projectCtxKey 项目鉴权上下文键。
type projectCtxKey string

// ProjectRoleContextKey 项目角色上下文键：RequireRole 优先读取该值（API Key 鉴权注入），
// 存在时按注入角色校验，否则按成员关系查询。
const ProjectRoleContextKey projectCtxKey = "project_role"

// roleRank 角色权限等级（owner > admin > developer > viewer）。
var roleRank = map[string]int{
	model.ProjectRoleOwner:     4,
	model.ProjectRoleAdmin:     3,
	model.ProjectRoleDeveloper: 2,
	model.ProjectRoleViewer:    1,
}

// ValidRole 校验角色是否合法。
func ValidRole(role string) bool {
	_, ok := roleRank[role]
	return ok
}

// RoleRank 返回角色权限等级；非法角色返回 0。
func RoleRank(role string) int { return roleRank[role] }

// MemberRole 返回用户在项目中的角色；非成员返回 ErrNoAccess。
func (s *Service) MemberRole(ctx context.Context, projectID, userID uuid.UUID) (string, error) {
	if s.db == nil {
		return "", errors.New("service is not initialized")
	}
	var member model.ProjectMember
	err := s.db.WithContext(ctx).Select("role").Where("project_id = ? AND user_id = ?", projectID, userID).First(&member).Error
	if err != nil {
		return "", ErrNoAccess
	}
	return member.Role, nil
}

// RequireRole 校验角色等级 >= minRole；不满足返回 ErrNoAccess。
// 支持 API Key 场景：上下文已注入项目角色时（middleware 完成鉴权），直接按注入角色校验。
func (s *Service) RequireRole(ctx context.Context, projectID, userID uuid.UUID, minRole string) error {
	if override, ok := ctx.Value(ProjectRoleContextKey).(string); ok {
		if RoleRank(override) < RoleRank(minRole) {
			return ErrNoAccess
		}
		return nil
	}
	role, err := s.MemberRole(ctx, projectID, userID)
	if err != nil {
		return err
	}
	if RoleRank(role) < RoleRank(minRole) {
		return ErrNoAccess
	}
	return nil
}
