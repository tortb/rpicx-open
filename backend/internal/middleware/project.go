package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/project"
)

type projectContextKey string

const (
	ProjectIDContextKey projectContextKey = "project_id"
)

// ProjectID 从请求上下文读取项目 ID。
func ProjectID(r *http.Request) (uuid.UUID, bool) {
	id, ok := r.Context().Value(ProjectIDContextKey).(uuid.UUID)
	return id, ok
}

// ProjectRole 从请求上下文读取当前用户的项目角色。
func ProjectRole(r *http.Request) (string, bool) {
	role, ok := r.Context().Value(project.ProjectRoleContextKey).(string)
	return role, ok
}

// RequireProjectRole 校验当前用户是 {projectId} 路径段对应项目的成员且角色等级 >= minRole。
// 禁止通过修改 project_id 越权访问其他项目。
func RequireProjectRole(db *gorm.DB, minRole string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := UserID(r)
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			projectID, err := uuid.Parse(r.PathValue("projectId"))
			if err != nil {
				writeJSONError(w, http.StatusNotFound, "project not found")
				return
			}
			var projectRecord model.Project
			if err := db.WithContext(r.Context()).Select("id").First(&projectRecord, "id = ?", projectID).Error; err != nil {
				writeJSONError(w, http.StatusNotFound, "project not found")
				return
			}
			var member model.ProjectMember
			err = db.WithContext(r.Context()).Select("role").Where("project_id = ? AND user_id = ?", projectID, userID).First(&member).Error
			if err != nil || project.RoleRank(member.Role) < project.RoleRank(minRole) {
				writeJSONError(w, http.StatusForbidden, "forbidden")
				return
			}
			ctx := context.WithValue(r.Context(), ProjectIDContextKey, projectID)
			ctx = context.WithValue(ctx, project.ProjectRoleContextKey, member.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireProjectRoleAdmin 校验 admin+ 权限的便捷包装。
func RequireProjectRoleAdmin(db *gorm.DB) func(http.Handler) http.Handler {
	return RequireProjectRole(db, model.ProjectRoleAdmin)
}
