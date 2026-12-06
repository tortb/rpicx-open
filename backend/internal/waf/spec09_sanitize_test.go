package waf

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// S-41 回归：WAF 拦截日志必须过与访问日志同一套脱敏。
// 该表在归档白名单里，明文 query 等于把 SSE 的 access_token 复制进日志表、
// 归档文件与用户桶备份，令牌在有效期内可被任何能读日志的人重放。
func TestIngestSanitizesQueryAndMatchedArg(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	// 与既有测试一致：sqlite 不接受 Postgres 的 inet/jsonb 默认值，用最小原生 DDL。
	if err := db.Exec(`CREATE TABLE waf_block_logs (
		id TEXT PRIMARY KEY, source_ip TEXT, method TEXT, path TEXT, query TEXT, host TEXT,
		rule_id TEXT, rule_group TEXT, message TEXT, matched_arg TEXT, action TEXT,
		status_code INTEGER, user_agent TEXT, node_name TEXT, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	node := "itest-" + uuid.New().String()[:8]
	token := uuid.NewString()

	if _, err := svc.Ingest(ctx, []BlockEvent{{
		SourceIP: "203.0.113.231", Method: "GET", Path: "/api/v1/events/assets",
		Query: "access_token=" + token + "&limit=20", MatchedArg: "header:Authorization: Bearer " + token,
		RuleID: "spec09", Action: "block", NodeName: node, CreatedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	var row model.WafBlockLog
	if err := db.Where("node_name = ? AND rule_id = ?", node, "spec09").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row.Query, token) {
		t.Fatalf("query 仍含明文令牌：%q", row.Query)
	}
	if !strings.Contains(row.Query, "access_token=") || !strings.Contains(row.Query, "limit=20") {
		t.Fatalf("脱敏应保留参数名与非敏感值，got %q", row.Query)
	}
	if strings.Contains(row.MatchedArg, token) {
		t.Fatalf("matched_arg 仍含明文令牌：%q", row.MatchedArg)
	}
}
