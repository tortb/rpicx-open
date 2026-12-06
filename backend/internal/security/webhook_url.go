package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

// ValidateWebhookURL 校验 webhook 目标 URL：仅允许 http(s)，且解析出的地址不得落在私网/保留网段。
func ValidateWebhookURL(ctx context.Context, raw string) error {
	return ValidateExternalURL(ctx, raw)
}

// ValidateExternalURL 校验由管理员配置、服务端会主动访问的外部服务地址（webhook、
// 对象存储 endpoint、第三方服务网关等）：仅允许 http(s)，且不得指向私网/保留网段。
func ValidateExternalURL(ctx context.Context, raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return errors.New("URL must use http or https")
	}
	host := parsed.Hostname()
	if host == "" || parsed.User != nil {
		return errors.New("URL host is invalid")
	}
	return ValidateExternalHost(ctx, host)
}

// ValidateExternalHost 解析主机名并拒绝任何落在私网/保留网段的地址（SSRF 防护）。
// webhook 目标与对象存储 endpoint 共用同一判定。
func ValidateExternalHost(ctx context.Context, host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return errors.New("host is required")
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return fmt.Errorf("resolve host: %w", err)
	}
	if len(addresses) == 0 {
		return errors.New("host has no address")
	}
	for _, address := range addresses {
		if BlockedAddress(address.Unmap()) {
			return errors.New("cannot point to private or reserved network")
		}
	}
	return nil
}

// blockedPrefixes 是 Go 的 IsPrivate/IsLoopback/IsLinkLocal* 覆盖不到、但仍不可出网的网段。
// 这些地址同时用于用户可填的存储 endpoint 与 webhook 目标，屏蔽它们只影响「本就不可路由」的目标。
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // 本网络（部分实现等价于本机）
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF 协议指派（NAT 发现 / PCP）
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // 保留（含受限广播 255.255.255.255）
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT（阿里云元数据 100.100.100.200 落在此段）
	netip.MustParsePrefix("100::/64"),        // IPv6 discard-only
	netip.MustParsePrefix("2001:db8::/32"),   // IPv6 文档段
	netip.MustParsePrefix("3fff::/20"),       // IPv6 文档段
}

// 未纳入 198.18.0.0/15（设备基准测试段）：开发机上常见的 DNS fake-IP 代理
// （Clash/mihomo 等）会把所有域名解析到该段，纳入后每条出网校验都无法通过测试；
// 该段在真实云环境本就不可路由，屏蔽收益低于把合法解析全判成内网的破坏面。

// BlockedAddress 判断地址是否属于禁止访问的私网/保留网段。
func BlockedAddress(address netip.Addr) bool {
	if !address.IsValid() {
		return true
	}
	address = address.Unmap().WithZone("")
	if address.Is6() && tunnelledToBlockedAddress(address) {
		return true
	}
	if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() ||
		address.IsLinkLocalMulticast() || address.IsMulticast() || address.IsUnspecified() {
		return true
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

// tunnelledToBlockedAddress 解出 6to4（2002::/16）与 Teredo（2001::/32）里内嵌的 IPv4
// 目的地址并按同一规则判定。只看 IPv6 段的话，`2002:0a00:0001::`（内嵌 10.0.0.1）
// 这类写法会绕过全部 v4 私网屏蔽。
func tunnelledToBlockedAddress(address netip.Addr) bool {
	b := address.As16()
	switch {
	case b[0] == 0x20 && b[1] == 0x02:
		return BlockedAddress(netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}))
	case b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x00 && b[3] == 0x00:
		// Teredo：64..95 位是中转服务器 IPv4，96..127 位是按位取反存放的对端 IPv4。
		server := netip.AddrFrom4([4]byte{b[8], b[9], b[10], b[11]})
		peer := netip.AddrFrom4([4]byte{byte(^b[12]), byte(^b[13]), byte(^b[14]), byte(^b[15])})
		return BlockedAddress(server) || BlockedAddress(peer)
	}
	return false
}
