package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/project"
)

// projectPathBase 项目作用域路由的公共前缀（其后第一段是项目 ID）。
const projectPathBase = "/api/v1/projects/"

// dataPlaneSegments 允许用 API Key 调用的项目子路径首段。
// 控制面（members/domains/storages/api-keys/logs/项目详情）即便只读也必须走登录会话：
// read scope 的 Key 常见于 CI 与第三方集成，一旦泄露不应连带暴露项目配置、
// 存储 bucket/凭证元数据与成员名单（这些是进一步攻击的地图，不是数据）。
var dataPlaneSegments = map[string]bool{"uploads": true, "files": true}

// projectSubpath 返回项目 ID 之后的首段子路径；非项目路由或项目详情路由返回 ""。
func projectSubpath(path string) string {
	if !strings.HasPrefix(path, projectPathBase) {
		return ""
	}
	parts := strings.Split(strings.Trim(path[len(projectPathBase):], "/"), "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// RequireProjectAPIKey 通过 X-API-Key 头校验项目 API Key（数据面操作专用）：
//   - minRole=viewer 需 read scope；minRole=developer 需 upload scope；
//   - 管理面操作（admin/owner）拒绝 API Key，必须使用登录会话；
//   - 控制面只读接口（见 dataPlaneSegments）同样拒绝 API Key。
//
// 成功后将项目 ID 与由 scope 映射出的角色注入上下文，service 端按注入角色校验。
func RequireProjectAPIKey(svc *project.Service, minRole string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requiredScope, role := scopeForMinRole(minRole)
			if requiredScope == "" {
				writeJSONError(w, http.StatusForbidden, "管理操作需要使用登录会话，不支持 API Key")
				return
			}
			raw := r.Header.Get("X-API-Key")
			if raw == "" {
				writeJSONError(w, http.StatusUnauthorized, "缺少 X-API-Key")
				return
			}
			projectID, err := uuid.Parse(r.PathValue("projectId"))
			if err != nil {
				writeJSONError(w, http.StatusNotFound, "project not found")
				return
			}
			if !dataPlaneSegments[projectSubpath(r.URL.Path)] {
				writeJSONError(w, http.StatusForbidden, "该接口不支持 API Key 调用，请使用登录会话")
				return
			}
			apiKey, err := svc.AuthenticateAPIKey(r.Context(), projectID, raw, requiredScope)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "API Key 无效、已撤销或无对应权限（需要 "+requiredScope+" scope）")
				return
			}
			ctx := context.WithValue(r.Context(), ProjectIDContextKey, projectID)
			// M1 修复：Key 只是凭据，不能替代成员关系。必须在注入角色「之前」
			// 用 DB 实测角色复核 —— 原实现把声明的 minRole 当作权威注入，
			// 下游 RequireRole 见到上下文角色即短路，于是被 RemoveMember
			// 或降级为 viewer 的用户仍可凭旧 Key 走 developer 级写入。
			if apiKey.UserID != uuid.Nil {
				if err := svc.RequireRole(r.Context(), projectID, apiKey.UserID, minRole); err != nil {
					writeJSONError(w, http.StatusForbidden, "API Key 所属账号已无该项目权限")
					return
				}
			}
			ctx = context.WithValue(ctx, project.ProjectRoleContextKey, role)
			// 注入 Key 所属用户：下游依赖 UserID（审计、配额、上传归属）不再拿到空值。
			if apiKey.UserID != uuid.Nil {
				ctx = context.WithValue(ctx, UserIDContextKey, apiKey.UserID)
			}
			// 回填 API 调用记录，外层访问日志中间件据此写 api_access_logs。
			MarkAPICall(r.Context(), apiKey.ID, projectID, apiKey.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// scopeForMinRole 返回 API Key 需要的 scope 与注入的项目角色。
// admin/owner 返回空 scope 表示不支持 API Key。
func scopeForMinRole(minRole string) (requiredScope, role string) {
	switch minRole {
	case model.ProjectRoleViewer:
		return "read", model.ProjectRoleViewer
	case model.ProjectRoleDeveloper:
		return "upload", model.ProjectRoleDeveloper
	default:
		return "", ""
	}
}
