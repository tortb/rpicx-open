package waf

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/rpicx-open/backend/internal/model"
)

func TestNormalizeCIDR(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"203.0.113.5", "203.0.113.5/32", false},
		{" 203.0.113.5 ", "203.0.113.5/32", false},
		{"203.0.113.0/24", "203.0.113.0/24", false},
		// 主机位非零的 CIDR 必须归一化成网络地址，否则边缘按前缀匹配时会漏掉整段
		{"203.0.113.7/24", "203.0.113.0/24", false},
		{"2001:db8::1", "2001:db8::1/128", false},
		{"2001:db8::/64", "2001:db8::/64", false},
		{"", "", true},
		{"not-an-ip", "", true},
		{"203.0.113.5/33", "", true},
	}
	for _, c := range cases {
		got, err := NormalizeCIDR(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%q 应报错，实际得到 %q", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("%q → %q (%v)，期望 %q", c.in, got, err, c.want)
		}
	}
}

func TestNormalizeIP(t *testing.T) {
	if got := normalizeIP("203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("合法 IP 应原样返回，实际 %q", got)
	}
	// 带 zone 的链路本地地址与非法值都必须被拒（inet 列写入非法值会让整批插入失败）
	if got := normalizeIP("fe80::1%eth0"); got != "" {
		t.Fatalf("含 zone 的地址应拒收，实际 %q", got)
	}
	for _, bad := range []string{"", "  ", "999.1.1.1", "; DROP TABLE"} {
		if got := normalizeIP(bad); got != "" {
			t.Fatalf("非法输入 %q 应返回空串，实际 %q", bad, got)
		}
	}
}

func TestStatusAndActionNormalization(t *testing.T) {
	if got := statusOrZero(403); got != 403 {
		t.Fatalf("合法状态码应保留，实际 %d", got)
	}
	if got := statusOrZero(0); got != 0 {
		t.Fatalf("0 应视为未提供，实际 %d", got)
	}
	if got := statusOrZero(9999); got != 0 {
		t.Fatalf("越界状态码应归零，实际 %d", got)
	}
	if got := clamp("abcdef", 3); got != "abc" {
		t.Fatalf("超长字段应截断，实际 %q", got)
	}
}

func openWafTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func newWafService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db := openWafTestDB(t)
	svc, err := NewService(db)
	if err != nil {
		t.Fatal(err)
	}
	return svc, db
}

// marker 让本测试写入的行能被精确清理，不污染共享测试库的其他用例。
func marker() string {
	return "itest-" + uuid.New().String()[:8]
}

func TestIngestAndListBlocks(t *testing.T) {
	svc, db := newWafService(t)
	ctx := context.Background()
	node := marker()
	ipA, ipB := "203.0.113.201", "203.0.113.202"
	t.Cleanup(func() {
		db.Where("node_name = ?", node).Delete(&model.WafBlockLog{})
	})

	res, err := svc.Ingest(ctx, []BlockEvent{
		{SourceIP: ipA, Method: "GET", Path: "/api/x", RuleID: "942100", RuleGroup: "sqli", Message: "SQLi", Action: "block", StatusCode: 403, NodeName: node},
		{SourceIP: ipB, Method: "POST", Path: "/upload", RuleID: "rps-ua-1", RuleGroup: "scanner_ua", Action: "log_only", StatusCode: 200, NodeName: node},
		{SourceIP: "garbage", RuleID: "x", NodeName: node}, // 非法 IP：跳过而不是让整批失败
	})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if res.Accepted != 2 || res.Skipped != 1 {
		t.Fatalf("应接受 2 条、跳过 1 条，实际 %+v", res)
	}

	// 边缘没填 action 时按 block 记账：把已拦截记成已放行会误导误杀排查
	res2, err := svc.Ingest(ctx, []BlockEvent{{SourceIP: ipA, RuleID: "942100", NodeName: node}})
	if err != nil || res2.Accepted != 1 {
		t.Fatalf("默认 action 上报失败: %+v %v", res2, err)
	}
	var fallback model.WafBlockLog
	if err := db.Where("node_name = ? AND rule_id = ?", node, "942100").Order("created_at desc").First(&fallback).Error; err != nil {
		t.Fatal(err)
	}
	if fallback.Action != model.WafActionBlock {
		t.Fatalf("未提供 action 应记为 block，实际 %q", fallback.Action)
	}

	now := time.Now()
	q := BlockQuery{Start: now.Add(-time.Hour), End: now.Add(time.Hour), Limit: 50}
	items, total, err := svc.ListBlocks(ctx, q)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total < 3 || len(items) < 3 {
		t.Fatalf("窗口内应能查到本用例写入的 3 条，实际 total=%d len=%d", total, len(items))
	}

	// 按来源 IP 过滤：误杀排查的主路径
	only, onlyTotal, err := svc.ListBlocks(ctx, BlockQuery{
		Start: now.Add(-time.Hour), End: now.Add(time.Hour), SourceIP: ipA, NodeName: node,
	})
	if err != nil {
		t.Fatalf("filter by ip: %v", err)
	}
	if onlyTotal != 2 || len(only) != 2 {
		t.Fatalf("按 %s 过滤应得 2 条，实际 %d", ipA, onlyTotal)
	}
	for _, row := range only {
		if row.SourceIP == nil || *row.SourceIP != ipA {
			t.Fatalf("过滤结果混入其他 IP：%+v", row)
		}
	}

	if _, err := svc.Ingest(ctx, make([]BlockEvent, maxBatchEvents+1)); err == nil {
		t.Fatal("超出单批上限必须拒绝，否则内部接口可被用来灌爆日志表")
	}
}

func TestAllowlistLifecycle(t *testing.T) {
	svc, db := newWafService(t)
	ctx := context.Background()
	actor := marker()
	t.Cleanup(func() {
		db.Where("created_by = ?", actor).Delete(&model.WafAllowlist{})
	})

	row, err := svc.AddAllowlist(ctx, AllowlistInput{IPCidr: "203.0.113.55", Reason: "客户出口 IP 被误杀"}, actor)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if row.IPCidr != "203.0.113.55/32" {
		t.Fatalf("裸 IP 应规范成 /32，实际 %q", row.IPCidr)
	}
	if row.CreatedBy != actor {
		t.Fatalf("应记录操作人，实际 %q", row.CreatedBy)
	}

	// 同一 CIDR 再次提交视为更新：误杀现场管理员常常连点几次，报错会拖慢止血
	updated, err := svc.AddAllowlist(ctx, AllowlistInput{IPCidr: "203.0.113.55/32", Reason: "已确认是专线出口", RuleID: "942100"}, actor)
	if err != nil {
		t.Fatalf("re-add should update instead of erroring: %v", err)
	}
	if updated.ID != row.ID || updated.Reason == "" || updated.RuleID != "942100" {
		t.Fatalf("重复提交应更新原条目，实际 %+v", updated)
	}
	var count int64
	db.Model(&model.WafAllowlist{}).Where("created_by = ?", actor).Count(&count)
	if count != 1 {
		t.Fatalf("同一 CIDR 不应产生第二条记录，实际 %d 条", count)
	}

	// 全段加白等于关掉整个 WAF，必须拒绝
	for _, wide := range []string{"0.0.0.0/0", "::/0"} {
		if _, err := svc.AddAllowlist(ctx, AllowlistInput{IPCidr: wide}, actor); err == nil {
			t.Fatalf("%s 不应被接受", wide)
		}
	}
	// 过期的白名单不生效：否则加错的临时条目会永久放行
	expired := time.Now().Add(-time.Hour)
	if _, err := svc.AddAllowlist(ctx, AllowlistInput{IPCidr: "203.0.113.56", ExpiresAt: &expired}, actor); err == nil {
		t.Fatal("到期时间早于当前时间应拒绝")
	}
	past := time.Now().Add(-2 * time.Hour)
	manual := model.WafAllowlist{ID: uuid.New(), IPCidr: "203.0.113.57/32", Reason: "test", ExpiresAt: &past, CreatedBy: actor}
	if err := db.Create(&manual).Error; err != nil {
		t.Fatal(err)
	}
	items, err := svc.ListAllowlist(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.IPCidr == "203.0.113.57/32" {
			t.Fatal("已到期条目不应出现在生效列表里")
		}
	}

	snap, err := svc.Snapshot(ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	entries, ok := snap["entries"].([]SnapshotEntry)
	if !ok {
		t.Fatalf("snapshot entries 类型异常：%T", snap["entries"])
	}
	var seen bool
	for _, e := range entries {
		if e.IPCidr == "203.0.113.57/32" {
			t.Fatal("快照不应下发过期条目")
		}
		if e.IPCidr == "203.0.113.55/32" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("快照应包含生效条目")
	}
	if snap["ttl_seconds"] == nil || snap["generated_at"] == nil {
		t.Fatal("快照必须带生成时间与缓存时长，否则边缘无法判断新鲜度")
	}

	if err := svc.DeleteAllowlist(ctx, row.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := svc.DeleteAllowlist(ctx, uuid.New()); err == nil {
		t.Fatal("删除不存在的条目应报错")
	}
}
