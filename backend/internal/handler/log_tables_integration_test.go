package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/envload"
	"github.com/rpicx-open/backend/internal/model"
)

// openLogDB 用真实 Postgres 校验查询 SQL、列名映射与保留策略种子数据。
func openLogDB(t *testing.T) *gorm.DB {
	t.Helper()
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
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	if !db.Migrator().HasTable(&model.ViolationLog{}) {
		t.Skip("migration 0059 not applied")
	}
	return db
}

func decodeItems(t *testing.T, rec *httptest.ResponseRecorder) (int, []map[string]interface{}) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []map[string]interface{} `json:"items"`
		Total int                      `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return payload.Total, payload.Items
}

func TestLogQueryEndpointsAgainstRealDB(t *testing.T) {
	db := openLogDB(t)
	hub := audit.NewHub(db, audit.HubConfig{BufferSize: 64, BatchSize: 2, FlushInterval: 20 * time.Millisecond})
	assetID := uuid.New()
	ownerID := uuid.New()
	adminID := uuid.New()
	keyID := uuid.New()
	start := time.Now().Add(-time.Hour)
	ctx := context.Background()
	if err := hub.Violation(ctx, audit.ViolationEvent{AssetID: assetID, UserID: ownerID, Type: audit.ViolationAuditRejected, Detail: map[string]interface{}{"reason": "porn", "api_key": "sk-should vanish"}}); err != nil {
		t.Fatal(err)
	}
	if err := hub.UserAction(ctx, audit.UserActionEvent{UserID: ownerID, Action: "auth.login", IPAddress: "203.0.113.10", UserAgent: "pytest", Detail: map[string]interface{}{"method": "password"}}); err != nil {
		t.Fatal(err)
	}
	if err := hub.AdminAccess(ctx, audit.AdminAccessEvent{AdminID: adminID, Action: "admin.user.ban", TargetType: "user", TargetID: ownerID, IPAddress: "203.0.113.10", Detail: map[string]interface{}{"reason": "spam"}}); err != nil {
		t.Fatal(err)
	}
	if err := hub.ApiAccess(ctx, audit.ApiAccessEvent{APIKeyID: keyID, UserID: ownerID, Endpoint: "/api/v1/projects/x/assets", Method: "POST", StatusCode: 500, LatencyMs: 900, IPAddress: "203.0.113.10"}); err != nil {
		t.Fatal(err)
	}
	hub.Close()
	t.Cleanup(func() {
		db.Where("asset_id = ?", assetID).Delete(&model.ViolationLog{})
		db.Where("user_id = ?", ownerID).Delete(&model.UserActionLog{})
		db.Where("admin_id = ?", adminID).Delete(&model.AdminAccessLog{})
		db.Where("api_key_id = ?", keyID).Delete(&model.ApiAccessLog{})
	})

	handler, err := NewLogQueryHandler(db, hub)
	if err != nil {
		t.Fatal(err)
	}
	window := "start=" + start.Format(time.RFC3339) + "&end=" + time.Now().Add(time.Hour).Format(time.RFC3339)

	cases := []struct {
		name, path, column string
		value              interface{}
	}{
		{"violations", "/api/v1/admin/logs/violations?" + window + "&asset_id=" + assetID.String(), "violation_type", audit.ViolationAuditRejected},
		{"user-actions", "/api/v1/admin/logs/user-actions?" + window + "&user_id=" + ownerID.String() + "&action=auth.login", "action", "auth.login"},
		{"admin-access", "/api/v1/admin/logs/admin-access?" + window + "&admin_id=" + adminID.String(), "action", "admin.user.ban"},
		{"api-access", "/api/v1/admin/logs/api-access?" + window + "&api_key_id=" + keyID.String() + "&status=500&min_latency_ms=800", "method", "POST"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		handler.dispatch(t, tc.name)(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		total, items := decodeItems(t, rec)
		if total < 1 || len(items) == 0 {
			t.Fatalf("%s: total=%d items=%d", tc.name, total, len(items))
		}
		created := items[0]["created_at"].(string)
		if _, err := time.Parse(time.RFC3339Nano, created); err != nil {
			t.Fatalf("%s: created_at not rfc3339: %v", tc.name, err)
		}
		if got := items[0][tc.column]; got != tc.value {
			t.Fatalf("%s: %s=%v want %v (row=%v)", tc.name, tc.column, got, tc.value, items[0])
		}
	}

	// 违规 detail 必须已被脱敏
	rec := httptest.NewRecorder()
	handler.dispatch(t, "violations")(rec, httptest.NewRequest(http.MethodGet, cases[0].path, nil))
	_, items := decodeItems(t, rec)
	if body, _ := json.Marshal(items[0]); strings.Contains(string(body), "sk-should vanish") {
		t.Fatalf("secret stored in violation detail: %s", body)
	}

	// 保留策略种子数据：全部不少于 180 天（网安法第 21 条）
	rec = httptest.NewRecorder()
	handler.Retention(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/logs/retention", nil))
	_, policies := decodeItems(t, rec)
	if len(policies) < 5 {
		t.Fatalf("retention policies=%d want >=5", len(policies))
	}
	for _, p := range policies {
		online, _ := p["online_days"].(float64)
		backup, _ := p["backup_days"].(float64)
		if online < 180 || backup < 180 {
			t.Fatalf("policy %v below 180-day floor", p)
		}
	}
}

// dispatch 把测试用例名映射到对应 handler 方法，避免重复样板。
func (h *LogQueryHandler) dispatch(t *testing.T, name string) http.HandlerFunc {
	t.Helper()
	switch name {
	case "violations":
		return h.Violations
	case "user-actions":
		return h.UserActions
	case "admin-access":
		return h.AdminAccess
	case "api-access":
		return h.ApiAccess
	}
	t.Fatalf("unknown endpoint %q", name)
	return nil
}
