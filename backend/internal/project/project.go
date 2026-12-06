package project

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/storage"
)

var (
	ErrProjectNotFound   = errors.New("project not found")
	ErrProjectSlugTaken  = errors.New("slug already in use")
	ErrInvalidRole       = errors.New("invalid role")
	ErrOwnerCannotRemove = errors.New("owner cannot be removed")
	ErrSelfDemoteOwner   = errors.New("owner cannot change own role")
	ErrObjectNotApproved = errors.New("object not approved")
)

// CreateProject 创建项目：创建者自动成为 owner 成员。
func (s *Service) CreateProject(ctx context.Context, userID uuid.UUID, name, slug, description string) (*model.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("project name is required")
	}
	if len([]rune(name)) > 100 {
		return nil, errors.New("project name is too long")
	}
	slug = strings.TrimSpace(strings.ToLower(slug))
	if slug == "" {
		slug = slugify(name)
	}
	if !storage.ValidSlug(slug) {
		return nil, errors.New("slug may only contain lowercase letters, digits and hyphens")
	}
	if description == "" {
		description = ""
	}
	project := &model.Project{ID: uuid.New(), Name: name, Slug: slug, Description: description, CreatedBy: userID, Status: "active"}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.Project{}).Where("slug = ?", slug).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrProjectSlugTaken
		}
		if err := tx.Create(project).Error; err != nil {
			return err
		}
		member := &model.ProjectMember{ProjectID: project.ID, UserID: userID, Role: model.ProjectRoleOwner}
		return tx.Create(member).Error
	})
	if err != nil {
		return nil, err
	}
	return project, nil
}

// ListProjects 返回用户参与的项目（按创建时间倒序）。
func (s *Service) ListProjects(ctx context.Context, userID uuid.UUID) ([]model.Project, error) {
	var projects []model.Project
	err := s.db.WithContext(ctx).
		Joins("JOIN project_members ON project_members.project_id = projects.id").
		Where("project_members.user_id = ?", userID).
		Order("projects.created_at DESC").
		Find(&projects).Error
	return projects, err
}

// GetProject 返回项目详情与当前用户角色。
func (s *Service) GetProject(ctx context.Context, projectID, userID uuid.UUID) (*model.Project, string, error) {
	var project model.Project
	if err := s.db.WithContext(ctx).First(&project, "id = ?", projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", ErrProjectNotFound
		}
		return nil, "", err
	}
	role, err := s.MemberRole(ctx, projectID, userID)
	if err != nil {
		return nil, "", ErrNoAccess
	}
	return &project, role, nil
}

// UpdateProject 更新项目（admin+）。
func (s *Service) UpdateProject(ctx context.Context, projectID, userID uuid.UUID, name, slug, description string) error {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleAdmin); err != nil {
		return err
	}
	var project model.Project
	if err := s.db.WithContext(ctx).First(&project, "id = ?", projectID).Error; err != nil {
		return ErrProjectNotFound
	}
	if name != "" {
		name = strings.TrimSpace(name)
		if name == "" || len([]rune(name)) > 100 {
			return errors.New("invalid project name")
		}
		project.Name = name
	}
	if slug != "" {
		slug = strings.TrimSpace(strings.ToLower(slug))
		if !storage.ValidSlug(slug) {
			return errors.New("slug may only contain lowercase letters, digits and hyphens")
		}
		if slug != project.Slug {
			var count int64
			if err := s.db.WithContext(ctx).Model(&model.Project{}).Where("slug = ? AND id != ?", slug, project.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrProjectSlugTaken
			}
			project.Slug = slug
		}
	}
	project.Description = description
	return s.db.WithContext(ctx).Model(&project).Updates(map[string]interface{}{"name": project.Name, "slug": project.Slug, "description": project.Description}).Error
}

// DeleteProject 删除项目（仅 owner），级联清理成员/日志/API Key/上传会话。
func (s *Service) DeleteProject(ctx context.Context, projectID, userID uuid.UUID) error {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleOwner); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, target := range []interface{}{
			&model.ProjectMember{},
			&model.ProjectLog{},
			&model.ProjectAPIKey{},
			&model.UploadSession{},
		} {
			if err := tx.Where("project_id = ?", projectID).Delete(target).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ?", projectID).Delete(&model.Project{}).Error
	})
}

// AddMember 添加/更新项目成员角色（admin+）。
func (s *Service) AddMember(ctx context.Context, projectID, actorID, memberUserID uuid.UUID, role string) error {
	if err := s.RequireRole(ctx, projectID, actorID, model.ProjectRoleAdmin); err != nil {
		return err
	}
	if !ValidRole(role) {
		return ErrInvalidRole
	}
	if memberUserID == actorID && role != model.ProjectRoleOwner {
		return errors.New("cannot demote yourself below owner")
	}
	// 不允许把角色提升为 owner（owner 只有一个且不可转让），owner 必须通过 owner 转让流程
	if role == model.ProjectRoleOwner {
		return errors.New("use owner transfer to assign the owner role")
	}
	member := &model.ProjectMember{ProjectID: projectID, UserID: memberUserID, Role: role, CreatedAt: time.Now()}
	var existing int64
	if err := s.db.WithContext(ctx).Model(&model.ProjectMember{}).Where("project_id = ? AND user_id = ?", projectID, memberUserID).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		// S-08 修复：检查目标当前角色，禁止通过 AddMember 变更 owner。
		// owner 的 user_id 可由任意 viewer 经 ListMembers 取得，此路径必须封堵。
		var currentRole string
		if err := s.db.WithContext(ctx).Model(&model.ProjectMember{}).
			Where("project_id = ? AND user_id = ?", projectID, memberUserID).
			Select("role").Row().Scan(&currentRole); err != nil {
			return err
		}
		if currentRole == model.ProjectRoleOwner {
			return errors.New("cannot change the owner's role; use owner transfer instead")
		}
		return s.db.WithContext(ctx).Model(&model.ProjectMember{}).
			Where("project_id = ? AND user_id = ?", projectID, memberUserID).
			Update("role", role).Error
	}
	return s.db.WithContext(ctx).Create(member).Error
}

// TransferOwnership 转让 owner（仅当前 owner）。
func (s *Service) TransferOwnership(ctx context.Context, projectID, currentOwnerID, newOwnerID uuid.UUID) error {
	role, err := s.MemberRole(ctx, projectID, currentOwnerID)
	if err != nil || role != model.ProjectRoleOwner {
		return ErrNoAccess
	}
	if _, err := s.MemberRole(ctx, projectID, newOwnerID); err != nil {
		return errors.New("target user is not a member")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.ProjectMember{}).Where("project_id = ? AND user_id = ?", projectID, currentOwnerID).Update("role", model.ProjectRoleAdmin).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ProjectMember{}).Where("project_id = ? AND user_id = ?", projectID, newOwnerID).Update("role", model.ProjectRoleOwner).Error; err != nil {
			return err
		}
		return tx.Model(&model.Project{}).Where("id = ?", projectID).Update("created_by", newOwnerID).Error
	})
}

// RemoveMember 移除成员（admin+；不能移除 owner，不能移除自己）。
func (s *Service) RemoveMember(ctx context.Context, projectID, actorID, memberUserID uuid.UUID) error {
	if err := s.RequireRole(ctx, projectID, actorID, model.ProjectRoleAdmin); err != nil {
		return err
	}
	if memberUserID == actorID {
		return errors.New("cannot remove yourself")
	}
	role, err := s.MemberRole(ctx, projectID, memberUserID)
	if err != nil {
		return errors.New("member not found")
	}
	if role == model.ProjectRoleOwner {
		return ErrOwnerCannotRemove
	}
	return s.db.WithContext(ctx).Where("project_id = ? AND user_id = ?", projectID, memberUserID).Delete(&model.ProjectMember{}).Error
}

// ListMembers 列出项目成员（viewer+）。
func (s *Service) ListMembers(ctx context.Context, projectID, userID uuid.UUID) ([]model.ProjectMember, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleViewer); err != nil {
		return nil, err
	}
	var members []model.ProjectMember
	err := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at ASC").Find(&members).Error
	return members, err
}

func slugify(name string) string {
	replacer := strings.NewReplacer(" ", "-", "_", "-", ".", "-")
	slug := strings.ToLower(replacer.Replace(strings.TrimSpace(name)))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	slug = strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "project"
	}
	if len(slug) > 48 {
		slug = slug[:48]
	}
	return fmt.Sprintf("%s-%s", slug, randomHex(3))
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strings.Repeat("0", n*2)
	}
	return hex.EncodeToString(b)[:n*2]
}
