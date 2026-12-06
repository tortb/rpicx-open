package storage

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rpicx-open/backend/internal/security"
)

// ValidateEndpointForProvider 校验云存储 endpoint 的安全性：按 provider 规范化（OSS 会补全
// .aliyuncs.com 或剥离误写的 bucket 前缀）后，要求其解析出的地址全部落在公网。
// local 或空 endpoint 不校验（local 的 endpoint 是本地路径）。
func ValidateEndpointForProvider(ctx context.Context, provider, endpoint, bucket string) error {
	if strings.EqualFold(strings.TrimSpace(provider), "local") {
		return nil
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	if strings.EqualFold(strings.TrimSpace(provider), "oss") {
		b := bucket
		endpoint = normalizeOSSEndpoint(endpoint, &b)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" {
		return errors.New("invalid endpoint")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("endpoint must use http or https")
	}
	return security.ValidateExternalHost(ctx, parsed.Hostname())
}

// guardedTransport 返回带私网地址拦截的 HTTP Transport，供各云存储 SDK 使用。
func guardedTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = safeDialContext
	return transport
}

// safeDialContext 在建立 TCP 连接前解析并校验目标地址，拒绝私网/保留网段。
// 配置校验与实际连接之间存在时间窗（DNS 重绑定），在拨号层再校验一次可闭合该窗口。
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, resolved := range addresses {
		ip := resolved.Unmap()
		if security.BlockedAddress(ip) {
			lastErr = errors.New("storage endpoint resolves to private or reserved network")
			continue
		}
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = errors.New("storage endpoint has no usable address")
	}
	return nil, lastErr
}
