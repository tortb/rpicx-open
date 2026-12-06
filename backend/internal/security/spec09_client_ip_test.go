package security

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// S-52 回归：只有回环/内网对端才能让我们采纳转发头。链路本地段（169.254.0.0/16、
// fe80::/10）原本也被当成可信代理，而能对 API 直连出链路本地地址的只有同一 L2
// 广播域里的机器 —— 那正好是能伪造 X-Real-IP、污染限流键与审计来源 IP 的位置。
func TestClientIPTrustBoundary(t *testing.T) {
	cases := []struct {
		peer       string
		xRealIP    string
		want       string
		trustedDoc string
	}{
		{"127.0.0.1:54321", "203.0.113.9", "203.0.113.9", "回环代理可转发（既有部署形态）"},
		{"10.0.0.5:54321", "203.0.113.9", "203.0.113.9", "VPC 内网代理可转发"},
		{"169.254.169.169:54321", "203.0.113.9", "169.254.169.169", "链路本地对端不得采纳 X-Real-IP"},
		{"[fe80::1]:54321", "203.0.113.9", "fe80::1", "IPv6 链路本地同样不采信转发头"},
		{"198.51.100.7:54321", "203.0.113.9", "198.51.100.7", "公网直连一律忽略转发头"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tc.peer
		req.Header.Set("X-Real-IP", tc.xRealIP)
		if got := ClientIP(req); got != tc.want {
			t.Errorf("peer=%s: ClientIP=%q want %q（%s）", tc.peer, got, tc.want, tc.trustedDoc)
		}
	}
}

// 修复只收紧信任边界，不得破坏既有的合法性校验：转发头里的垃圾值不能污染结果。
func TestClientIPStillRejectsGarbageForwardedValues(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:443"
	req.Header.Set("X-Real-IP", "not-an-ip")
	req.Header.Set("X-Forwarded-For", "also-bad, 198.51.100.20")
	if got := ClientIP(req); got != "198.51.100.20" {
		t.Fatalf("应回退到 XFF 末项合法值，实际 %q", got)
	}
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.RemoteAddr = "127.0.0.1:443"
	req2.Header.Set("X-Real-IP", "1.2.3.4\r\nInjected: yes")
	if got := ClientIP(req2); got != "127.0.0.1" {
		t.Fatalf("非法 X-Real-IP 必须回退到对端地址，实际 %q", got)
	}
	// 逐跳剥离改造后仍要成立：整条 XFF 都是垃圾时回退 RemoteAddr，
	// 绝不回退 0.0.0.0 之类的占位值（占位值会让所有失败请求共用同一个限流键）。
	req3 := httptest.NewRequest("GET", "/", nil)
	req3.RemoteAddr = "127.0.0.1:443"
	req3.Header.Set("X-Forwarded-For", "not-an-ip, ;DROP TABLE, <script>x</script>")
	if got := ClientIP(req3); got != "127.0.0.1" {
		t.Fatalf("全垃圾 XFF 必须回退对端地址，实际 %q", got)
	}
}

// S-52 边界必须扛得住「配了 CDN 网段」这个变化：链路本地段与云元数据地址
// （169.254.169.169）任何时候都不能因为配置而变成可信代理，否则同 L2 广播域的
// 机器就能靠伪造 X-Real-IP/XFF 污染注册来源 IP 与限流键。
func TestClientIPLinkLocalStaysUntrustedEvenWithConfiguredProxies(t *testing.T) {
	res, err := NewClientIPResolver("198.51.100.0/24, 169.254.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	// 运维显式把链路本地段配进来时按配置生效（那是他们的选择），但**默认**绝不能信；
	// 默认集合下的行为由 TestClientIPTrustBoundary 锁定，这里额外锁住 XFF 路径。
	defaultRes, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	for _, peer := range []string{"169.254.169.169:54321", "[fe80::1]:54321"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = peer
		req.Header.Set("X-Real-IP", "203.0.113.9")
		req.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.9")
		if got := defaultRes.ClientIP(req); got != normalizeCandidateIP(peer) {
			t.Errorf("peer=%s: 默认集合下必须忽略转发头，实际 %q", peer, got)
		}
		if got := ClientIP(req); got != normalizeCandidateIP(peer) {
			t.Errorf("peer=%s: 包级默认解析器必须忽略转发头，实际 %q", peer, got)
		}
	}
	// 只有运维把该段显式写进 TRUSTED_PROXY_CIDRS 才生效（明确的 opt-in，不是默认）。
	metaReq := httptest.NewRequest("GET", "/", nil)
	metaReq.RemoteAddr = "169.254.169.169:54321"
	metaReq.Header.Set("X-Real-IP", "203.0.113.9")
	if got := res.ClientIP(metaReq); got != "203.0.113.9" {
		t.Errorf("显式配置的段应生效，实际 %q", got)
	}
}

// S-52 回归：Argon2id 的 m/t/p 全部取自存储串，校验前必须设上界，
// 否则一条被写坏的哈希（m=100 GiB）就能把「读库校验口令」放大成内存耗尽。
func TestVerifyPasswordBoundsArgon2Params(t *testing.T) {
	tooMuchMemory := "$argon2id$v=19$m=104857600,t=3,p=2$c2FsdHNhbHRzYWx0c2FsdA$aGVsbG93b3JsZGhlbGxvd29ybGQ"
	ok, err := VerifyPassword(tooMuchMemory, "anything")
	if err == nil || ok {
		t.Fatalf("超出上界的 m 必须报错并拒绝，实际 ok=%v err=%v", ok, err)
	}
	if !strings.Contains(err.Error(), "memory cost") {
		t.Fatalf("错误应指明内存代价超限，实际 %v", err)
	}
	tooManyThreads := "$argon2id$v=19$m=65536,t=3,p=200$c2FsdHNhbHRzYWx0c2FsdA$aGVsbG93b3JsZGhlbGxvd29ybGQ"
	if ok, err := VerifyPassword(tooManyThreads, "anything"); err == nil || ok {
		t.Fatalf("超出上界的 p 必须报错并拒绝，实际 ok=%v err=%v", ok, err)
	}
	tooManyIterations := "$argon2id$v=19$m=65536,t=99,p=2$c2FsdHNhbHRzYWx0c2FsdA$aGVsbG93b3JsZGhlbGxvd29ybGQ"
	if ok, err := VerifyPassword(tooManyIterations, "anything"); err == nil || ok {
		t.Fatalf("超出上界的 t 必须报错并拒绝，实际 ok=%v err=%v", ok, err)
	}
	// 哈希段本身超长（KeyLen 无界）同样必须拒绝
	longHash := "$argon2id$v=19$m=65536,t=3,p=2$c2FsdHNhbHRzYWx0c2FsdA$" + strings.Repeat("AAAA", 200)
	if ok, err := VerifyPassword(longHash, "anything"); err == nil || ok {
		t.Fatalf("超长哈希段必须报错并拒绝，实际 ok=%v err=%v", ok, err)
	}

	// 上界内的正常哈希（含 OWASP 基线与测试用的廉价参数）必须照常可校验。
	for _, params := range []Argon2Params{
		{Memory: 1024, Time: 1, Threads: 1, KeyLen: 32},
		DefaultArgon2Params,
	} {
		hash, err := HashPasswordWith("correct horse", params)
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := VerifyPassword(hash, "correct horse"); err != nil || !ok {
			t.Fatalf("合法参数（m=%d,t=%d,p=%d）校验失败: ok=%v err=%v", params.Memory, params.Time, params.Threads, ok, err)
		}
		if ok, err := VerifyPassword(hash, "wrong horse"); err != nil || ok {
			t.Fatalf("错误口令必须校验不通过: ok=%v err=%v", ok, err)
		}
	}
}
