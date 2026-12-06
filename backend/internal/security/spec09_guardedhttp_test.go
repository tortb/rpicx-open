package security

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// S-36 回归：出网客户端在拨号层复核目标地址（含 DNS 重绑定窗口），
// 并限制跳转次数；回环地址默认同样拦截（审查 L9），仅测试变体放行。
func TestGuardedDialRejectsBlockedLiterals(t *testing.T) {
	dial := GuardedDialContext(&net.Dialer{Timeout: 500 * time.Millisecond})
	for _, target := range []string{"10.255.255.1:80", "169.254.169.254:80", "100.100.100.200:80", "127.0.0.1:80", "[::1]:80"} {
		if _, err := dial(context.Background(), "tcp", target); err == nil || !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("%s 必须被拨号层直接拒绝，实际 err=%v", target, err)
		}
	}

	// 测试变体放行回环：httptest 与本机联调依赖这一点
	allowDial := GuardedDialContextAllowLoopback(&net.Dialer{Timeout: 500 * time.Millisecond})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if conn, acceptErr := ln.Accept(); acceptErr == nil {
			_ = conn.Close()
		}
	}()
	if _, err := allowDial(context.Background(), "tcp", ln.Addr().String()); err != nil {
		t.Fatalf("AllowLoopback 变体应放行回环: %v", err)
	}
}

func TestGuardedHTTPClientCapsRedirectsAndKeepsLoopbackWorking(t *testing.T) {
	client := GuardedHTTPClientAllowLoopback(5 * time.Second)

	// 严格客户端必须拒绝回环目标（审查 L9）
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer plainSrv.Close()
	if resp, err := GuardedHTTPClient(2 * time.Second).Get(plainSrv.URL); err == nil {
		resp.Body.Close()
		t.Fatal("默认客户端必须拒绝回环目标")
	}

	var redirector *httptest.Server
	redirector = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hop, _ := strconv.Atoi(r.URL.Query().Get("hop"))
		http.Redirect(w, r, fmt.Sprintf("%s/?hop=%d", redirector.URL, hop+1), http.StatusFound)
	}))
	defer redirector.Close()
	resp, err := client.Get(redirector.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("跳转环必须被上限截断")
	}
	if !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("错误必须说明跳转被截断，实际 %v", err)
	}

	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer plain.Close()
	resp2, err := client.Get(plain.URL)
	if err != nil {
		t.Fatalf("正常请求必须可用: %v", err)
	}
	defer resp2.Body.Close()
	body, err := io.ReadAll(resp2.Body)
	if err != nil || string(body) != "ok" {
		t.Fatalf("body=%q err=%v", body, err)
	}
}

// BoundedRead 必须截断超长响应，避免上游无界响应打爆内存。
func TestBoundedReadCapsBody(t *testing.T) {
	big := strings.NewReader(strings.Repeat("a", 4096))
	data, err := BoundedRead(big, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 1024 {
		t.Fatalf("读取长度=%d，必须截断到 1024", len(data))
	}
}
