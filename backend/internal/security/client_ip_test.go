package security

import (
	"net/http"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		realIP     string
		xff        string
		want       string
	}{
		{
			name:       "可信代理优先 X-Real-IP",
			remoteAddr: "127.0.0.1:52341",
			realIP:     "203.0.113.10",
			xff:        "203.0.113.10",
			want:       "203.0.113.10",
		},
		{
			name:       "XFF 取末项而非可伪造的首项",
			remoteAddr: "127.0.0.1:52341",
			xff:        "1.2.3.4, 198.51.100.7",
			want:       "198.51.100.7",
		},
		{
			name:       "可信代理无转发头时回退 RemoteAddr",
			remoteAddr: "10.0.0.5:40312",
			want:       "10.0.0.5",
		},
		{
			name:       "非可信对端忽略伪造的转发头",
			remoteAddr: "203.0.113.9:5555",
			realIP:     "1.2.3.4",
			xff:        "1.2.3.4",
			want:       "203.0.113.9",
		},
		{
			name:       "非法 X-Real-IP 回退到 XFF 末项",
			remoteAddr: "127.0.0.1:1",
			realIP:     "not-an-ip",
			xff:        "198.51.100.7",
			want:       "198.51.100.7",
		},
		{
			name:       "IPv6 去方括号与端口",
			remoteAddr: "[2001:db8::1]:443",
			want:       "2001:db8::1",
		},
		{
			name:       "IPv4-mapped IPv6 归一化",
			remoteAddr: "127.0.0.1:1",
			realIP:     "::ffff:1.2.3.4",
			want:       "1.2.3.4",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: tc.remoteAddr, Header: http.Header{}}
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := ClientIP(r); got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientIPNilRequest(t *testing.T) {
	if got := ClientIP(nil); got != "" {
		t.Fatalf("ClientIP(nil) = %q, want empty", got)
	}
}

// newRequest 构造一个没有真实 TCP 连接的请求（转发头按原样设置，绕过 net/http 的
// 头部规范化，才能测到 \r\n 这类伪造输入）。
func newRequest(remoteAddr, realIP string, xff ...string) *http.Request {
	r := &http.Request{RemoteAddr: remoteAddr, Header: http.Header{}}
	if realIP != "" {
		r.Header.Set("X-Real-IP", realIP)
	}
	for _, value := range xff {
		r.Header.Add("X-Forwarded-For", value)
	}
	return r
}

// ① 不可信来源（公网直连、没走可信代理）带着伪造 XFF/X-Real-IP 时必须一律忽略。
// 这是注册 IP 造假最直接的路径：只要 API 端口被人直连过一次，限流键与
// register_ip 就会被客户端自填的地址污染。
func TestClientIPUntrustedPeerIgnoresSpoofedChain(t *testing.T) {
	res, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	r := newRequest("203.0.113.9:5555", "1.2.3.4", "1.2.3.4, 198.51.100.7")
	if got := res.ClientIP(r); got != "203.0.113.9" {
		t.Fatalf("不可信对端必须回退 RemoteAddr，实际 %q", got)
	}
	// 末项是合法值也不能采信（旧实现按末项取，等于把伪造权交给客户端）
	if got := res.ClientIP(newRequest("198.51.100.7:1", "", "1.2.3.4, 203.0.113.9")); got != "198.51.100.7" {
		t.Fatalf("不可信对端的 XFF 末项不得被采纳，实际 %q", got)
	}
	info := res.Trace(r)
	if info.PeerTrusted {
		t.Fatal("公网对端不应被判为可信代理")
	}
	if len(info.Warnings) == 0 {
		t.Fatal("对端不可信却带转发头时，诊断必须给出告警")
	}
}

// ② 可信代理 + XFF 多跳：从右向左逐跳剥离，只跳过可信代理，取第一个非可信地址。
// 绝不取第一个值 —— 首项是客户端可以自己填的。
func TestClientIPStripsTrustedHopsRightToLeft(t *testing.T) {
	// 198.51.100.0/24 模拟前置 CDN 网段；内置默认段（回环 + RFC1918）仍在。
	res, err := NewClientIPResolver("198.51.100.0/24")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, xff, want string
	}{
		{"CDN 段被剥掉后取真实客户端", "1.2.3.4, 203.0.113.77, 198.51.100.9", "203.0.113.77"},
		{"两个可信跳继续向左", "1.2.3.4, 198.51.100.9, 10.0.0.5", "1.2.3.4"},
		{"中间混入垃圾值不影响取真值", "1.2.3.4, not-an-ip, 203.0.113.77, 198.51.100.9", "203.0.113.77"},
		{"全链都是可信代理时回退对端", "198.51.100.9, 10.0.0.5", "127.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRequest("127.0.0.1:443", "", tc.xff)
			if got := res.ClientIP(r); got != tc.want {
				t.Fatalf("ClientIP(%q) = %q, want %q", tc.xff, got, tc.want)
			}
		})
	}
}

// ③ 对端可信时采信 X-Real-IP（边缘 nginx 用 $remote_addr 覆盖写入，客户端伪造不了）；
// 但 X-Real-IP 自己就是可信代理地址时（说明边缘没启用 real_ip 改写）要继续往 XFF 找。
func TestClientIPTrustedPeerXRealIP(t *testing.T) {
	res, err := NewClientIPResolver("198.51.100.0/24")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.ClientIP(newRequest("127.0.0.1:52341", "203.0.113.10", "1.2.3.4")); got != "203.0.113.10" {
		t.Fatalf("可信对端的 X-Real-IP 必须优先采信，实际 %q", got)
	}
	info := res.Trace(newRequest("127.0.0.1:52341", "203.0.113.10"))
	if info.Source != IPSourceXRealIP {
		t.Fatalf("采信依据应为 %s，实际 %q", IPSourceXRealIP, info.Source)
	}
	// X-Real-IP 是代理自己 → 落到 XFF 逐跳剥离
	if got := res.ClientIP(newRequest("127.0.0.1:52341", "127.0.0.1", "1.2.3.4, 203.0.113.66")); got != "203.0.113.66" {
		t.Fatalf("X-Real-IP 指向可信代理时不得作为来源，实际 %q", got)
	}
	// 对端不可信时 X-Real-IP 一律无效
	if got := res.ClientIP(newRequest("203.0.113.9:1", "1.2.3.4")); got != "203.0.113.9" {
		t.Fatalf("不可信对端的 X-Real-IP 必须忽略，实际 %q", got)
	}
}

// ④ 攻击者把可信代理 IP 塞进 XFF 末项：必须向左继续剥，得到真正的攻击者地址，
// 而不是「随意取第一个」，也不能被可信代理 IP 骗成回环地址。
func TestClientIPChainEndingWithTrustedProxyIsStripped(t *testing.T) {
	res, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.ClientIP(newRequest("127.0.0.1:443", "", "203.0.113.66, 127.0.0.1")); got != "203.0.113.66" {
		t.Fatalf("末项是可信代理时应继续向左取，实际 %q", got)
	}
	// 同一条链里首项是伪造的受害者地址：取最右的非可信跳，绝不能取首项
	if got := res.ClientIP(newRequest("127.0.0.1:443", "", "1.2.3.4, 203.0.113.66, 127.0.0.1")); got != "203.0.113.66" {
		t.Fatalf("不得取伪造的首项，实际 %q", got)
	}
	if got := ClientIP(newRequest("127.0.0.1:443", "", "192.0.2.8, 198.51.100.7")); got != "198.51.100.7" {
		t.Fatalf("默认配置下仍要取末项而非首项，实际 %q", got)
	}
}

// ⑤ IPv6 规范化：去 zone id、大小写统一、未压缩形式收敛为压缩形式。
func TestClientIPNormalizesIPv6(t *testing.T) {
	res, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remoteAddr, realIP, want string
	}{
		{"去 zone id 并小写", "[FE80::0001%eth0]:44321", "", "fe80::1"},
		{"未压缩形式压缩", "127.0.0.1:1", "2001:0DB8:0000:0000:0000:0000:0000:0001", "2001:db8::1"},
		{"IPv4-mapped 归一化", "127.0.0.1:1", "::ffff:203.0.113.10", "203.0.113.10"},
		{"带端口的 IPv6", "[2001:db8::1]:443", "", "2001:db8::1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := res.ClientIP(newRequest(tc.remoteAddr, tc.realIP)); got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
	// XFF 里的 IPv6 同样规范化
	if got := res.ClientIP(newRequest("127.0.0.1:1", "", "2001:0DB8::0A")); got != "2001:db8::a" {
		t.Fatalf("XFF 里的 IPv6 应压缩小写，实际 %q", got)
	}
}

// ⑥ 非法值一律回退 RemoteAddr（而不是 0.0.0.0 之类的占位值）。
func TestClientIPInvalidValuesFallBackToPeer(t *testing.T) {
	res, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.ClientIP(newRequest("127.0.0.1:1", "垃圾值", "not-an-ip, ;DROP TABLE")); got != "127.0.0.1" {
		t.Fatalf("非法转发值必须回退对端地址，实际 %q", got)
	}
	// 对端本身非法（unix socket 等）：返回空串，由入库层决定是否落占位值
	if got := res.ClientIP(newRequest("@unix", "203.0.113.9", "203.0.113.9")); got != "" {
		t.Fatalf("非法对端不得被转发头污染，实际 %q", got)
	}
	if got := res.ClientIP(newRequest("127.0.0.1:notaport", "")); got != "127.0.0.1" {
		t.Fatalf("端口段非法时仍要取到主机 IP，实际 %q", got)
	}
}

// 可信代理集合本身：默认值、追加语义、"none" 语义、整段地址拒绝、非法条目 fail-safe。
func TestNewClientIPResolverTrustedProxySet(t *testing.T) {
	t.Run("未配置时用内置默认段（回环+RFC1918，向后兼容）", func(t *testing.T) {
		res, err := NewClientIPResolver("")
		if err != nil {
			t.Fatalf("空配置不应报错: %v", err)
		}
		for _, trusted := range []string{"127.0.0.1", "::1", "10.1.2.3", "192.168.4.5", "172.20.0.9", "fd00::1"} {
			if !res.IsTrusted(trusted) {
				t.Errorf("%s 应属于默认可信代理段", trusted)
			}
		}
		for _, untrusted := range []string{"203.0.113.9", "169.254.169.169", "fe80::1", "192.0.2.8"} {
			if res.IsTrusted(untrusted) {
				t.Errorf("%s 不该被信任（链路本地段尤其不能信）", untrusted)
			}
		}
	})

	t.Run("配置段是追加语义，填入 CDN 网段即生效", func(t *testing.T) {
		res, err := NewClientIPResolver("198.51.100.0/24, 203.0.113.5")
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsTrusted("198.51.100.9") || !res.IsTrusted("203.0.113.5") || !res.IsTrusted("127.0.0.1") {
			t.Fatal("配置的 CDN 段与内置回环段都应可信（同机 OpenResty 不能被配置挤掉）")
		}
		if res.IsTrusted("192.0.2.9") || res.IsTrusted("203.0.113.6") {
			t.Fatal("CDN 段外的地址不得被判为可信代理")
		}
		// 主机位非零的 CIDR 归一化成网络地址后再显示
		if got := res.TrustedProxyCIDRs(); got[len(got)-2] != "198.51.100.0/24" {
			t.Fatalf("生效段列表应含归一化后的 CDN 段，实际 %v", got)
		}
	})

	t.Run("none 丢弃内置默认段", func(t *testing.T) {
		res, err := NewClientIPResolver("none, 198.51.100.0/24")
		if err != nil {
			t.Fatal(err)
		}
		if res.IsTrusted("127.0.0.1") || res.IsTrusted("10.0.0.5") {
			t.Fatal("显式 none 后内置段不得再生效")
		}
		if !res.IsTrusted("198.51.100.9") {
			t.Fatal("none 之后配置段仍应生效")
		}
		if len(res.TrustedProxyCIDRs()) != 1 {
			t.Fatalf("生效段应只剩配置项，实际 %v", res.TrustedProxyCIDRs())
		}
	})

	t.Run("整段地址与非法条目 fail-safe 回退内置默认段", func(t *testing.T) {
		for _, raw := range []string{"0.0.0.0/0", "::/0", "not-a-cidr", "203.0.113.5/33"} {
			res, err := NewClientIPResolver(raw)
			if err == nil {
				t.Fatalf("%q 必须报错（信任全世界等于没有信任模型）", raw)
			}
			if res == nil {
				t.Fatalf("%q 出错时也要返回可用解析器", raw)
			}
			if res.IsTrusted("203.0.113.9") || !res.IsTrusted("127.0.0.1") {
				t.Fatalf("%q 应回退为仅内置默认段，实际信任面异常", raw)
			}
			if res.ConfigError() == nil {
				t.Fatalf("诊断接口需要读到配置错误，实际为 nil")
			}
		}
	})

	t.Run("IPv4-mapped 配置段折叠成 IPv4 段", func(t *testing.T) {
		res, err := NewClientIPResolver("::ffff:198.51.100.0/120")
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsTrusted("198.51.100.9") {
			t.Fatal("::ffff: 写法的 CDN 段应等价于 IPv4 段")
		}
	})
}

// 装配入口：main.go 调一次 ConfigureTrustedProxyCIDRs 后，包级 ClientIP（以及所有
// 既有调用点、限速键）立刻按新的可信代理集合解析。
func TestConfigureTrustedProxyCIDRsDrivesPackageClientIP(t *testing.T) {
	t.Cleanup(func() {
		if err := ConfigureTrustedProxyCIDRs(""); err != nil {
			t.Fatalf("复位默认可信段失败: %v", err)
		}
	})

	spoofed := newRequest("198.51.100.9:443", "", "1.2.3.4, 203.0.113.77")
	if got := ClientIP(spoofed); got != "198.51.100.9" {
		t.Fatalf("未配置 CDN 段时应取对端地址，实际 %q", got)
	}
	if err := ConfigureTrustedProxyCIDRs("198.51.100.0/24"); err != nil {
		t.Fatal(err)
	}
	if got := ClientIP(spoofed); got != "203.0.113.77" {
		t.Fatalf("填入 CDN 网段后应逐跳剥离得到真实客户端，实际 %q", got)
	}
	if got := DefaultClientIPResolver().TrustedProxyConfig(); got != "198.51.100.0/24" {
		t.Fatalf("诊断接口应读到当前配置，实际 %q", got)
	}
}

// ConfigureTrustedProxyCIDRsFromEnv 让 TRUSTED_PROXY_CIDRS 成为唯一开关（不改代码）。
func TestConfigureTrustedProxyCIDRsFromEnv(t *testing.T) {
	t.Cleanup(func() { _ = ConfigureTrustedProxyCIDRs("") })
	t.Setenv(EnvTrustedProxyCIDRS, "203.0.113.0/24")
	if err := ConfigureTrustedProxyCIDRsFromEnv(); err != nil {
		t.Fatal(err)
	}
	r := newRequest("203.0.113.9:1", "", "1.2.3.4, 198.51.100.77")
	if got := ClientIP(r); got != "198.51.100.77" {
		t.Fatalf("env 配置的 CDN 段未生效，实际 %q", got)
	}
}

// Trace 是诊断接口的数据源：必须带原值与依据，且多个 XFF 头要能被识别出来。
func TestTraceClientIPLooksLikeTheRawRequest(t *testing.T) {
	r := newRequest("127.0.0.1:443", "203.0.113.10", "1.2.3.4", "198.51.100.8")
	r.Header.Set("Cookie", "session=secret-value")
	res, err := NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	info := res.Trace(r)
	if info.ClientIP != "203.0.113.10" || info.Source != IPSourceXRealIP {
		t.Fatalf("解析结果异常: %+v", info)
	}
	if info.PeerIP != "127.0.0.1" || !info.PeerTrusted {
		t.Fatalf("对端信息异常: %+v", info)
	}
	if len(info.XForwardedFor) != 2 || info.XForwardedFor[0] != "1.2.3.4" {
		t.Fatalf("XFF 必须按原值逐个给出，实际 %v", info.XForwardedFor)
	}
	if info.XRealIP != "203.0.113.10" || info.RemoteAddr != "127.0.0.1:443" {
		t.Fatalf("原值回显不完整: %+v", info)
	}
	if len(info.Warnings) == 0 {
		t.Fatal("多个 X-Forwarded-For 头是异常信号，诊断必须提示")
	}
}

// inet 列写入层：非法/空一律回退 UnknownIP，绝不返回空串（既有坑）。
func TestNormalizeIPForStore(t *testing.T) {
	cases := []struct{ in, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{" 203.0.113.9 ", "203.0.113.9"},
		{"203.0.113.9:8080", "203.0.113.9"},
		{"[2001:DB8::1]:443", "2001:db8::1"},
		{"", UnknownIP},
		{"garbage:80", UnknownIP},   // 旧实现会把 "garbage" 当 IP 写进 inet 列
		{"fe80::1%eth0", UnknownIP}, // zone id 不入库
		{"; DROP TABLE", UnknownIP},
	}
	for _, tc := range cases {
		if got := NormalizeIPForStore(tc.in); got != tc.want {
			t.Errorf("NormalizeIPForStore(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
