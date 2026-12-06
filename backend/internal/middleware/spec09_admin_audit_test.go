package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
)

type recordingWriter struct {
	entries []audit.Entry
}

func (w *recordingWriter) Log(_ context.Context, entry audit.Entry) error {
	w.entries = append(w.entries, entry)
	return nil
}

// authedInner 模拟真实链路：鉴权中间件解析出用户后回填调用者，再交给业务 handler。
func authedInner(actor uuid.UUID, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		MarkAdminActor(r.Context(), actor)
		w.WriteHeader(status)
	})
}

// S-28 回归：管理面写接口必须统一留痕（含调用者、资源、路径、响应码）。
// 原实现按「某个 handler 构造函数是否带 auditLogger」决定有无审计，
// SMTP/存储/审核开关/webhook/WAF 白名单/日志保留策略全部无痕。
func TestAdminAuditRecordsAdminWritesWithActor(t *testing.T) {
	actor := uuid.New()
	sink := &recordingWriter{}
	handler := AdminAudit(sink, func(*http.Request) string { return "203.0.113.9" }, authedInner(actor, http.StatusOK))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/mail-configs", nil)
	request.Header.Set("User-Agent", "spec09-admin-audit")
	handler.ServeHTTP(recorder, request)

	if len(sink.entries) != 1 {
		t.Fatalf("admin write must be audited once, got %d", len(sink.entries))
	}
	entry := sink.entries[0]
	if entry.ActorID == nil || *entry.ActorID != actor {
		t.Fatalf("actor id = %v, want %v", entry.ActorID, actor)
	}
	if entry.Resource != "mail-configs" {
		t.Fatalf("resource = %q", entry.Resource)
	}
	if entry.Action != "admin.config.post" {
		t.Fatalf("action = %q", entry.Action)
	}
	if entry.IPAddress != "203.0.113.9" || entry.UserAgent == "" {
		t.Fatalf("ip=%q ua=%q", entry.IPAddress, entry.UserAgent)
	}
	meta, ok := entry.Metadata.(map[string]interface{})
	if !ok || meta["path"] != "/api/v1/admin/mail-configs" || meta["status"] != http.StatusOK {
		t.Fatalf("metadata = %#v", entry.Metadata)
	}
}

// 被拒绝的管理写操作同样要留痕：削弱防线的第一步往往是 403 的尝试。
// Spec 17-12 之后 Resource 落映射表登记的对象类型（waf_allowlist），
// 路径首段仍在 metadata.path / metadata.object_type 里可查。
func TestAdminAuditRecordsDeniedWrites(t *testing.T) {
	sink := &recordingWriter{}
	handler := AdminAudit(sink, nil, authedInner(uuid.New(), http.StatusForbidden))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodDelete, "/api/v1/admin/waf/allowlist/1", nil))
	if len(sink.entries) != 1 {
		t.Fatalf("denied admin write must still be audited, got %d", len(sink.entries))
	}
	meta := sink.entries[0].Metadata.(map[string]interface{})
	if meta["status"] != http.StatusForbidden {
		t.Fatalf("status = %v", meta["status"])
	}
	if sink.entries[0].Resource != "waf_allowlist" {
		t.Fatalf("resource = %q", sink.entries[0].Resource)
	}
	if sink.entries[0].Action != audit.ActionAdminWafAllowlistDelete {
		t.Fatalf("action = %q, want 映射表登记的删除动作", sink.entries[0].Action)
	}
	if meta["object_key"] != "1" {
		t.Fatalf("非 UUID 的对象主键要落 metadata.object_key，实际 = %v", meta["object_key"])
	}
}

// 只读接口与业务接口不留痕，否则审计会被翻页查询淹没。
func TestAdminAuditSkipsReadsAndNonAdminPaths(t *testing.T) {
	sink := &recordingWriter{}
	handler := AdminAudit(sink, nil, authedInner(uuid.New(), http.StatusOK))
	for _, request := range []struct {
		method, path string
	}{
		{http.MethodGet, "/api/v1/admin/mail-configs"},
		{http.MethodHead, "/api/v1/admin/waf/"},
		{http.MethodOptions, "/api/v1/admin/webhooks"},
		{http.MethodPost, "/api/v1/projects/1/assets"},
	} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(request.method, request.path, nil))
	}
	if len(sink.entries) != 0 {
		t.Fatalf("reads and non-admin writes must not be audited, got %+v", sink.entries)
	}
}

// 未鉴权（拿不到调用者）时不得写出 ActorID 为空的「幽灵审计」，
// 但也绝不能因此跳过请求本身。
func TestAdminAuditPassesThroughWhenActorMissing(t *testing.T) {
	sink := &recordingWriter{}
	handler := AdminAudit(sink, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/admin/cdn-configs", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("wrapper must not swallow the inner response, got %d", recorder.Code)
	}
	if len(sink.entries) != 0 {
		t.Fatalf("unauthenticated request must not produce an audit row, got %+v", sink.entries)
	}
}
