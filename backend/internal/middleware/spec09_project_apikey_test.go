package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/project"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
)

type fakeStorageLoader struct{ cfg model.StorageConfig }

func (l fakeStorageLoader) LoadStorageConfig(context.Context, uuid.UUID) (model.StorageConfig, error) {
	return l.cfg, nil
}
func (l fakeStorageLoader) DefaultStorageConfig(context.Context) (model.StorageConfig, error) {
	return l.cfg, nil
}

// newProjectService 构造带项目表的最小 sqlite service（A7/M1 回归用）。
func newProjectService(t *testing.T) (*project.Service, *gorm.DB, uuid.UUID, uuid.UUID) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE users (id BLOB PRIMARY KEY, banned_at DATETIME, deleted_at DATETIME)`,
		`CREATE TABLE projects (id BLOB PRIMARY KEY, name TEXT NOT NULL, slug TEXT NOT NULL UNIQUE, description TEXT NOT NULL DEFAULT '', created_by BLOB NOT NULL, status TEXT NOT NULL DEFAULT 'active', created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE project_members (project_id BLOB NOT NULL, user_id BLOB NOT NULL, role TEXT NOT NULL DEFAULT 'viewer', created_at DATETIME, PRIMARY KEY (project_id, user_id))`,
		`CREATE TABLE project_api_keys (id BLOB PRIMARY KEY, project_id BLOB NOT NULL, user_id BLOB NOT NULL, name TEXT NOT NULL, key_hash TEXT NOT NULL UNIQUE, key_prefix TEXT NOT NULL, scopes TEXT NOT NULL DEFAULT '[]', last_used_at DATETIME, revoked_at DATETIME, expires_at DATETIME, created_at DATETIME, updated_at DATETIME)`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	enc, _ := security.NewEncrypter(make([]byte, 32))
	factory, err := storage.NewFactory(enc)
	if err != nil {
		t.Fatal(err)
	}
	cfg := model.StorageConfig{ID: uuid.New(), Name: "test", Driver: "local", Endpoint: t.TempDir(), Bucket: "local", Credentials: []byte(`{}`), Enabled: true}
	router, err := storage.NewRouter(factory, fakeStorageLoader{cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := project.NewService(db, router)
	if err != nil {
		t.Fatal(err)
	}
	owner := uuid.New()
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, owner).Error; err != nil {
		t.Fatal(err)
	}
	item, err := svc.CreateProject(context.Background(), owner, "APIKey Project", "apikey-project", "")
	if err != nil {
		t.Fatal(err)
	}
	return svc, db, owner, item.ID
}

func insertUser(t *testing.T, db *gorm.DB, id uuid.UUID) {
	t.Helper()
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, id).Error; err != nil {
		t.Fatal(err)
	}
}

func callWithAPIKey(t *testing.T, svc *project.Service, minRole, projectID, rawKey string) (int, string, string) {
	t.Helper()
	return callOnPathWithAPIKey(t, svc, minRole, "/api/v1/projects/"+projectID+"/files", projectID, rawKey)
}

// callOnPathWithAPIKey 按完整 URL 路径调用中间件（路径决定数据面/控制面判定）。
func callOnPathWithAPIKey(t *testing.T, svc *project.Service, minRole, path, projectID, rawKey string) (int, string, string) {
	t.Helper()
	nextCalled := "next-not-called"
	handler := RequireProjectAPIKey(svc, minRole)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, _ := r.Context().Value(project.ProjectRoleContextKey).(string)
		nextCalled = role
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.SetPathValue("projectId", projectID)
	req.Header.Set("X-API-Key", rawKey)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder.Code, recorder.Body.String(), nextCalled
}

// S-31 回归：API Key 只能触达数据面。read scope 的 Key 常用于 CI/第三方集成，
// 泄露后不应连带交出项目的配置面（成员名单、存储与 Key 清单、项目日志）。
// 原实现按路由声明的 minRole 放行，viewer 级路由（含全部控制面只读接口）对 API Key 开放。
func TestRequireProjectAPIKeyRejectsControlPlanePaths(t *testing.T) {
	svc, _, owner, projectID := newProjectService(t)
	raw, _, err := svc.IssueAPIKey(context.Background(), projectID, owner, "read-only", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/projects/" + projectID.String()
	for _, path := range []string{
		base,
		base + "/members",
		base + "/logs",
		base + "/storages",
		base + "/storages/" + uuid.NewString(),
		base + "/storages/aliyun/status",
		base + "/domains",
		base + "/api-keys",
		base + "/logs",
	} {
		code, body, nextCalled := callOnPathWithAPIKey(t, svc, model.ProjectRoleViewer, path, projectID.String(), raw)
		if code != http.StatusForbidden || nextCalled != "next-not-called" {
			t.Fatalf("control-plane path %s must be refused for API Key: status=%d next=%q body=%s", path, code, nextCalled, body)
		}
	}
	// 数据面必须照常可用（修复只收紧控制面，不得打断上传/列文件的正常用途）。
	for _, path := range []string{base + "/files", base + "/uploads", base + "/files/presign"} {
		if code, _, role := callOnPathWithAPIKey(t, svc, model.ProjectRoleViewer, path, projectID.String(), raw); code != http.StatusNoContent || role != model.ProjectRoleViewer {
			t.Fatalf("data-plane path %s must stay reachable: status=%d role=%q", path, code, role)
		}
	}
	// CDN 刷新属管理面：既被路径判定挡住，也被 admin 角色无 scope 挡住。
	if code, _, nextCalled := callOnPathWithAPIKey(t, svc, model.ProjectRoleAdmin, base+"/files/purge", projectID.String(), raw); code != http.StatusForbidden || nextCalled != "next-not-called" {
		t.Fatalf("admin-level path must be refused for API Key: status=%d next=%q", code, nextCalled)
	}
}

// M1 回归：API Key 只证明「凭据有效」，不能替代成员关系。
// 原实现把路由声明的 minRole 当作权威注入上下文，下游 RequireRole 见到注入角色即短路，
// 于是被移出项目（或降级）的成员仍可凭旧 Key 走 developer 级写入。
func TestRequireProjectAPIKeyRejectsRemovedMember(t *testing.T) {
	svc, db, owner, projectID := newProjectService(t)
	ctx := context.Background()
	member := uuid.New()
	insertUser(t, db, member)
	if err := svc.AddMember(ctx, projectID, owner, member, model.ProjectRoleAdmin); err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.IssueAPIKey(ctx, projectID, member, "ci", []string{"read", "upload"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// 基线：成员关系正常时 developer 级路由放行，且注入角色为 developer。
	if code, _, role := callWithAPIKey(t, svc, model.ProjectRoleDeveloper, projectID.String(), raw); code != http.StatusNoContent || role != model.ProjectRoleDeveloper {
		t.Fatalf("active member: status=%d role=%q", code, role)
	}

	if err := svc.RemoveMember(ctx, projectID, owner, member); err != nil {
		t.Fatal(err)
	}
	code, body, nextCalled := callWithAPIKey(t, svc, model.ProjectRoleDeveloper, projectID.String(), raw)
	if code != http.StatusForbidden {
		t.Fatalf("removed member's key must be refused with 403, got %d body=%s (next handler ran with role %q)", code, body, nextCalled)
	}
}

// M1 回归：降级为 viewer 后 upload 级路由必须被拒，但 viewer 级路由仍可用
// （修复只收紧权限，不得误伤合法的低权限访问）。
func TestRequireProjectAPIKeyHonoursDemotedRole(t *testing.T) {
	svc, db, owner, projectID := newProjectService(t)
	ctx := context.Background()
	member := uuid.New()
	insertUser(t, db, member)
	if err := svc.AddMember(ctx, projectID, owner, member, model.ProjectRoleAdmin); err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.IssueAPIKey(ctx, projectID, member, "ci", []string{"read", "upload"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AddMember(ctx, projectID, owner, member, model.ProjectRoleViewer); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := callWithAPIKey(t, svc, model.ProjectRoleDeveloper, projectID.String(), raw); code != http.StatusForbidden {
		t.Fatalf("demoted member must not reach developer routes, got %d", code)
	}
	if code, _, role := callWithAPIKey(t, svc, model.ProjectRoleViewer, projectID.String(), raw); code != http.StatusNoContent || role != model.ProjectRoleViewer {
		t.Fatalf("demoted member keeps viewer access: status=%d role=%q", code, role)
	}
}

// M1 配套：Key 所属用户必须被注入上下文，供下游审计/配额/归属使用。
func TestRequireProjectAPIKeyInjectsOwnerUserID(t *testing.T) {
	svc, _, owner, projectID := newProjectService(t)
	ctx := context.Background()
	raw, _, err := svc.IssueAPIKey(ctx, projectID, owner, "owner-key", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got uuid.UUID
	handler := RequireProjectAPIKey(svc, model.ProjectRoleViewer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserID(r)
		if !ok || id != owner {
			t.Fatalf("injected user id = %v ok=%v, want %v", id, ok, owner)
		}
		got = id
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projectID.String()+"/files", nil)
	req.SetPathValue("projectId", projectID.String())
	req.Header.Set("X-API-Key", raw)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent || got != owner {
		t.Fatalf("status=%d got=%v", recorder.Code, got)
	}
}

// 越权基线：其他项目的 Key 一律 401（不泄露项目是否存在）。
func TestRequireProjectAPIKeyRejectsForeignProject(t *testing.T) {
	svc, db, ownerA, projectA := newProjectService(t)
	ctx := context.Background()
	raw, _, err := svc.IssueAPIKey(ctx, projectA, ownerA, "a-key", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	ownerB := uuid.New()
	insertUser(t, db, ownerB)
	other, err := svc.CreateProject(ctx, ownerB, "Victim", "victim", "")
	if err != nil {
		t.Fatal(err)
	}
	code, respBody, nextCalled := callWithAPIKey(t, svc, model.ProjectRoleViewer, other.ID.String(), raw)
	if code != http.StatusUnauthorized {
		t.Fatalf("foreign project key must be 401, got %d body=%s (next handler ran with role %q)", code, respBody, nextCalled)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(respBody), &payload); err != nil || payload["error"] == "" {
		t.Fatalf("401 must carry an error message: %s", respBody)
	}
}
