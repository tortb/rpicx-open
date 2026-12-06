package auth

import (
	"net/http/httptest"
	"testing"

	"github.com/rpicx-open/backend/internal/security"
)

// Spec 16 §16(b)：OAuth / 验证码免密注册过去把 register_ip 写死成 0.0.0.0，
// 等于这类账号完全没有溯源。真实客户端 IP 必须由调用链透传进来。
func TestRegisterExternalRecordsRealClientIP(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{Argon2: testArgon2Params()})

	user, err := service.RegisterExternal("oauth@example.com", "OAuth User", "203.0.113.77")
	if err != nil {
		t.Fatalf("register external: %v", err)
	}
	if user.RegisterIP != "203.0.113.77" || user.LastLoginIP != "203.0.113.77" {
		t.Fatalf("注册来源应是被透传的真实 IP，实际 register=%q last=%q", user.RegisterIP, user.LastLoginIP)
	}

	// 确实拿不到请求 IP 时才落占位值，且绝不能是空串（inet 列写入空串整条 INSERT 失败）
	fallback, err := service.RegisterExternal("nofallback@example.com", "No IP", "")
	if err != nil {
		t.Fatalf("register external without ip: %v", err)
	}
	if fallback.RegisterIP != security.UnknownIP || fallback.RegisterIP == "" {
		t.Fatalf("缺失 IP 应回退 %s，实际 %q", security.UnknownIP, fallback.RegisterIP)
	}

	// 带端口/未压缩 IPv6 之类的原始值要在入库前规范化
	normalized, err := service.RegisterExternal("v6@example.com", "V6", "[2001:0DB8::0001]:443")
	if err != nil {
		t.Fatalf("register external with ipv6: %v", err)
	}
	if normalized.RegisterIP != "2001:db8::1" {
		t.Fatalf("IPv6 必须压缩小写后入库，实际 %q", normalized.RegisterIP)
	}
}

// 端到端锁定「伪造首跳 + 同机可信代理」这条链路：注册写进库的必须是逐跳剥离后的
// 真实客户端，而不是攻击者自填的 X-Forwarded-For 第一项。
func TestRegisterAccountUsesStrippedClientIP(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{Argon2: testArgon2Params()})

	req := httptest.NewRequest("POST", "/api/v1/auth/register", nil)
	req.RemoteAddr = "127.0.0.1:52341" // 同机 OpenResty，属可信代理
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.231")

	metadata := SessionMetadata{
		DeviceName: SessionDeviceName(req.UserAgent()),
		UserAgent:  req.UserAgent(),
		IPAddress:  NormalizeIP(security.ClientIP(req)),
	}
	user, err := service.RegisterAccount("strip@example.com", "StrongPass123!", "Strip", metadata)
	if err != nil {
		t.Fatalf("register account: %v", err)
	}
	if user.RegisterIP != "203.0.113.231" {
		t.Fatalf("register_ip 必须是剥掉伪造首项后的真实客户端，实际 %q", user.RegisterIP)
	}
}

// auth.NormalizeIP 只是 security 的别名式委托（保留历史导出名），行为随统一模块收紧：
// 旧实现会把 "garbage:80" 的主机段 "garbage" 直接当 IP 返回，写进 inet 列就是脏数据。
func TestNormalizeIPDelegatesToSecurityModule(t *testing.T) {
	cases := []struct{ in, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{"203.0.113.9:1234", "203.0.113.9"},
		{"[fe80::1]:443", "fe80::1"},
		{"garbage:80", security.UnknownIP},
		{"", security.UnknownIP},
		{"; DROP TABLE", security.UnknownIP},
	}
	for _, tc := range cases {
		if got := NormalizeIP(tc.in); got != tc.want {
			t.Errorf("NormalizeIP(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
