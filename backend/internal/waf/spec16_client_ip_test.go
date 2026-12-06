package waf

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// openWafMemDB 建一张与 waf_block_logs 同列名的最小 sqlite 表（inet/jsonb 在 sqlite
// 下不可用，沿用 spec09_sanitize_test.go 的做法）。
func openWafMemDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE waf_block_logs (
		id TEXT PRIMARY KEY, source_ip TEXT, method TEXT, path TEXT, query TEXT, host TEXT,
		rule_id TEXT, rule_group TEXT, message TEXT, matched_arg TEXT, action TEXT,
		status_code INTEGER, user_agent TEXT, node_name TEXT, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

// Spec 16 §16(b)：WAF 拦截日志的来源 IP 必须是**真实客户端**，而不是客户端可以自填的
// X-Forwarded-For 首项，也不能是同一台机器上的 OpenResty 自己。
// 边缘用 nginx real_ip 把 $remote_addr 改写成真实来源后上报；后端这一侧同样只有
// internal/security 一个解析/清洗点，因此这里锁定「解析 → 入库」是同一条链路。
func TestIngestStoresRealClientIPNotSpoofedFirstHop(t *testing.T) {
	db := openWafMemDB(t)
	svc, err := NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	node := "itest-" + uuid.New().String()[:8]

	// 同机 OpenResty（回环对端）+ 客户端伪造的首项：逐跳剥离后取真实客户端 203.0.113.200
	spoofed := httptest.NewRequest("GET", "/api/v1/assets", nil)
	spoofed.RemoteAddr = "127.0.0.1:52341"
	spoofed.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.200")
	realIP := security.ClientIP(spoofed)
	if realIP != "203.0.113.200" {
		t.Fatalf("统一模块应剥掉伪造首项，实际 %q", realIP)
	}
	if _, err := svc.Ingest(ctx, []BlockEvent{{
		SourceIP: realIP, Method: "GET", Path: "/api/v1/assets", RuleID: "spec16",
		Action: "block", NodeName: node, CreatedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	var row model.WafBlockLog
	if err := db.Where("node_name = ? AND rule_id = ?", node, "spec16").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.SourceIP == nil || *row.SourceIP != "203.0.113.200" {
		t.Fatalf("入库来源应为真实客户端 IP，实际 %+v", row.SourceIP)
	}

	// 攻击者绕过边缘直连（对端不可信）时，伪造的 XFF 一律失效，入库是直连地址本身
	direct := httptest.NewRequest("GET", "/api/v1/assets", nil)
	direct.RemoteAddr = "198.51.100.7:44321"
	direct.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.200")
	if got := security.ClientIP(direct); got != "198.51.100.7" {
		t.Fatalf("不可信对端必须用直连地址，实际 %q", got)
	}
	if _, err := svc.Ingest(ctx, []BlockEvent{{
		SourceIP: security.ClientIP(direct), RuleID: "spec16-direct", Action: "block",
		NodeName: node, CreatedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatalf("ingest: %v", err)
	}
	var directRow model.WafBlockLog
	if err := db.Where("node_name = ? AND rule_id = ?", node, "spec16-direct").First(&directRow).Error; err != nil {
		t.Fatal(err)
	}
	if directRow.SourceIP == nil || *directRow.SourceIP != "198.51.100.7" {
		t.Fatalf("伪造链路不得入库成 1.2.3.4，实际 %+v", directRow.SourceIP)
	}
}

// 第二套清洗实现必须消失：这里的 normalizeIP 就是 internal/security 那一个。
// IPv6 的大小写/未压缩/zone 形式在 waf_block_logs 与 sessions/audit_logs 里必须长成一样。
func TestNormalizeIPSharesSecurityImplementation(t *testing.T) {
	cases := []struct{ in, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{" 203.0.113.9 ", "203.0.113.9"},
		{"203.0.113.9:8080", "203.0.113.9"},
		{"[2001:0DB8::0001]:443", "2001:db8::1"},
		{"::ffff:203.0.113.9", "203.0.113.9"},
		{"fe80::1%eth0", ""},
		{"not-an-ip", ""},
	}
	for _, tc := range cases {
		if got := normalizeIP(tc.in); got != tc.want {
			t.Errorf("normalizeIP(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := security.NormalizeIP(tc.in); got != tc.want {
			t.Errorf("security.NormalizeIP(%q) = %q, want %q（两处必须是同一实现）", tc.in, got, tc.want)
		}
	}
}
