package audit

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// allowLoopbackClient 供测试连本机 httptest：生产客户端默认拦截回环（审查 L9）。
func allowLoopbackClient() *http.Client {
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DialContext: security.GuardedDialContextAllowLoopback(nil)},
	}
}

// 预留给独立日志服务器的转发通道：批量 gzip JSONL + Bearer 鉴权 + 出口再脱敏。
func TestHTTPForwarderPushesRedactedBatch(t *testing.T) {
	var gotAuth, gotCount, gotEncoding string
	received := make(chan []string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCount = r.Header.Get("X-Rpicx-Log-Count")
		gotEncoding = r.Header.Get("Content-Encoding")
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Errorf("gzip: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(gz)
		var lines []string
		for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
		received <- lines
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	forwarder := NewHTTPForwarder(srv.URL, "collector-token")
	forwarder.client = allowLoopbackClient()
	owner := uuid.New()
	batch := []SunkRow{
		{Table: "user_action_logs", Row: &model.UserActionLog{
			ID: uuid.New(), UserID: owner, Action: "auth.login", Detail: datatypes.JSON(`{"password":"hunter2","method":"password"}`),
		}},
		{Table: "api_access_logs", Row: &model.ApiAccessLog{ID: uuid.New(), Endpoint: "/api/v1/projects/x/assets", Method: "POST", StatusCode: 201, LatencyMs: 12}},
	}
	if err := forwarder.Write(context.Background(), batch); err != nil {
		t.Fatal(err)
	}
	lines := <-received
	if len(lines) != 2 {
		t.Fatalf("lines=%d", len(lines))
	}
	if gotAuth != "Bearer collector-token" || gotCount != "2" || gotEncoding != "gzip" {
		t.Fatalf("headers auth=%q count=%q encoding=%q", gotAuth, gotCount, gotEncoding)
	}
	var first struct {
		Table string          `json:"table"`
		Row   json.RawMessage `json:"row"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first.Table != "user_action_logs" {
		t.Fatalf("table=%q", first.Table)
	}
	if strings.Contains(lines[0], "hunter2") {
		t.Fatalf("secret forwarded: %s", lines[0])
	}
	if !strings.Contains(lines[1], "/api/v1/projects/x/assets") {
		t.Fatalf("api row lost fields: %s", lines[1])
	}
	if sent, failed := forwarder.Stats(); sent != 2 || failed != 0 {
		t.Fatalf("stats sent=%d failed=%d", sent, failed)
	}
}

func TestHTTPForwarderDisabledWithoutEndpoint(t *testing.T) {
	f := NewHTTPForwarder("", "")
	if f.Enabled() {
		t.Fatal("empty endpoint must not enable forwarding")
	}
	if err := f.Write(context.Background(), []SunkRow{{Table: "audit_logs", Row: &model.AuditLog{}}}); err != nil {
		t.Fatalf("disabled forwarder should no-op: %v", err)
	}
	// 非 https 的公网地址必须被拒绝（审查 L10）
	if insecure := NewHTTPForwarder("http://logs.example.com/ingest", "t"); insecure.Enabled() {
		t.Fatal("plain http endpoint must be rejected")
	}
}

func TestHTTPForwarderReportsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	f := NewHTTPForwarder(srv.URL, "t")
	f.client = allowLoopbackClient()
	if err := f.Write(context.Background(), []SunkRow{{Table: "audit_logs", Row: &model.AuditLog{ID: uuid.New()}}}); err == nil {
		t.Fatal("expected error on 503")
	}
	if _, failed := f.Stats(); failed != 1 {
		t.Fatalf("failed=%d", failed)
	}
}
