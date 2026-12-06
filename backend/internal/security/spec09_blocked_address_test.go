package security

import (
	"net/netip"
	"testing"
)

// S-34 回归：SSRF 屏蔽段必须覆盖 Go 内置判定漏掉的保留网段，
// 并且要能看穿 6to4 / Teredo 这类「把 IPv4 目的地藏在 IPv6 里」的写法。
// 注：198.18.0.0/15 有意不纳入 —— 开发机上常见的 DNS fake-IP 代理占用该段，
// 纳入会让所有「合法公网域名」被判成内网（见 webhook_url.go 的说明）。
func TestBlockedAddressCoversReservedRangesAndTunnels(t *testing.T) {
	blocked := []string{
		// 内置判定已覆盖的
		"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "169.254.169.254", "::1", "fe80::1",
		"100.100.100.200", // 阿里云元数据（CGNAT 段内）
		"224.0.0.1", "ff02::1", "0.0.0.0",
		// 本轮补齐的
		"0.1.2.3",          // 0.0.0.0/8
		"192.0.0.1",        // IETF 协议指派
		"192.0.2.1",        // TEST-NET-1
		"198.51.100.1",     // TEST-NET-2
		"203.0.113.1",      // TEST-NET-3
		"240.0.0.1",        // 保留
		"255.255.255.255",  // 受限广播
		"100::1",           // IPv6 discard-only
		"2001:db8::1",      // IPv6 文档
		"2002:0a00:0001::", // 6to4 → 10.0.0.1
		"2002:7f00:0001::", // 6to4 → 127.0.0.1
		"2001:0000:0000:0000:0a00:0001:ffff:ffff", // Teredo → 服务器 10.0.0.1
	}
	for _, raw := range blocked {
		address, err := netip.ParseAddr(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", raw, err)
		}
		if !BlockedAddress(address) {
			t.Errorf("BlockedAddress(%s) = false, want true", raw)
		}
	}

	allowed := []string{
		"1.2.3.4", "198.18.0.1", // 普通公网 + 有意放行的 fake-IP 段
		"2606:4700::1", "2001:4860:4860::8888",
		"2002:0102:0304::", // 6to4 → 1.2.3.4（公网，不应因形似内网而被拒）
	}
	for _, raw := range allowed {
		address, err := netip.ParseAddr(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", raw, err)
		}
		if BlockedAddress(address) {
			t.Errorf("BlockedAddress(%s) = true, want false（正常云厂商/CDN 地址不得被拒）", raw)
		}
	}
}

// 修复不得只收紧屏蔽段而丢掉原有的 fail-closed 语义：非法/空地址一律拒绝。
func TestBlockedAddressRejectsInvalidValues(t *testing.T) {
	if !BlockedAddress(netip.Addr{}) {
		t.Error("zero Addr must be treated as blocked")
	}
	mapped, _ := netip.ParseAddr("::ffff:10.0.0.1")
	if !BlockedAddress(mapped) {
		t.Error("IPv4-mapped private address must be blocked")
	}
	zoned, _ := netip.ParseAddr("fe80::1%eth0")
	if !BlockedAddress(zoned) {
		t.Error("link-local address with zone must be blocked")
	}
}
