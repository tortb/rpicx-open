package security

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// maxGuardedRedirects 出网客户端允许的最大跳转次数。
const maxGuardedRedirects = 3

// GuardedDialContext 包装 net.Dialer：解析主机并逐个复核目标 IP，命中私网/保留段
// 即拒绝（含回环：生产出网请求没有合法理由访问同机管理端口，审查 L9）。
// 这补上了配置期校验与真正拨号之间的 DNS 重绑定窗口（S-36）：
// 校验后我们固定拨号到已复核的 IP，不再给解析器第二次机会。
func GuardedDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return guardedDialContext(dialer, false)
}

// GuardedDialContextAllowLoopback 仅供本机开发/测试放行回环地址；
// 生产代码一律使用 GuardedDialContext。
func GuardedDialContextAllowLoopback(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return guardedDialContext(dialer, true)
}

func guardedDialContext(dialer *net.Dialer, allowLoopback bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	base := dialer
	if base == nil {
		base = &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
			literal = literal.Unmap()
			if BlockedAddress(literal) && !(allowLoopback && literal.IsLoopback()) {
				return nil, fmt.Errorf("blocked outbound address %s", host)
			}
			return base.DialContext(ctx, network, addr)
		}
		resolved, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(resolved) == 0 {
			return nil, fmt.Errorf("host %s has no address", host)
		}
		for _, ip := range resolved {
			ip = ip.Unmap()
			if BlockedAddress(ip) && !(allowLoopback && ip.IsLoopback()) {
				return nil, fmt.Errorf("host %s resolves to blocked address %s", host, ip)
			}
		}
		// 拨号固定到已校验的 IP，避免二次解析被重绑定利用。
		return base.DialContext(ctx, network, net.JoinHostPort(resolved[0].Unmap().String(), port))
	}
}

// GuardedHTTPClient 返回带出网保护的 HTTP 客户端：拨号层复核目标 IP + 限制跳转次数
// （每跳都会再次走拨号层，因此跳转目标同样受校验）。代理行为与默认 Transport 一致
// （尊重 HTTP(S)_PROXY 环境变量）。
func GuardedHTTPClient(timeout time.Duration) *http.Client {
	return newGuardedHTTPClient(timeout, GuardedDialContext(nil))
}

// GuardedHTTPClientAllowLoopback 仅供本机开发/测试：回环放行，其余保护与
// GuardedHTTPClient 相同。
func GuardedHTTPClientAllowLoopback(timeout time.Duration) *http.Client {
	return newGuardedHTTPClient(timeout, GuardedDialContextAllowLoopback(nil))
}

func newGuardedHTTPClient(timeout time.Duration, dial func(ctx context.Context, network, addr string) (net.Conn, error)) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			DialContext:     dial,
			MaxIdleConns:    4,
			IdleConnTimeout: 30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxGuardedRedirects {
				return fmt.Errorf("stopped after %d redirects", maxGuardedRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to unsupported scheme %q", req.URL.Scheme)
			}
			return nil
		},
	}
}

// BoundedRead 读取响应体但不超过 limit 字节（默认 1 MiB），
// 防止上游返回无界响应把进程内存打爆。
func BoundedRead(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = 1 << 20
	}
	return io.ReadAll(io.LimitReader(r, limit))
}
