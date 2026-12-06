package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// S-44：登录锁定键含来源 IP → 分布式来源的密码喷洒每换一个 IP 就重置计数，
// 5 次锁定实际不封顶。修复后账号维度与 IP 维度同时判定（与 mfa:user: 同口径）。
func loginStatus(t *testing.T, h *AuthHandler, email, password, ip string) int {
	t.Helper()
	data, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(data))
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	return rec.Code
}

func TestLoginLockoutCapsSprayingAcrossSourceIPs(t *testing.T) {
	h := newAuthHandler(t)
	for _, email := range []string{"victim@rpicx.test", "other@rpicx.test"} {
		rec := postJSON(t, h.Register, map[string]string{"email": email, "password": "StrongPass123!"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("register %s: status=%d body=%s", email, rec.Code, rec.Body.String())
		}
	}
	// 5 次失败来自 5 个不同出口 IP：旧实现每个 IP 各自成桶，账号永远不会被锁。
	for i := 1; i <= 5; i++ {
		ip := "10.9.0." + string(rune('0'+i))
		if got := loginStatus(t, h, "victim@rpicx.test", "WrongPass123!", ip); got != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错误口令 status=%d want 401", i, got)
		}
	}
	// 换到全新出口 IP 且口令正确也必须被拒：封顶的是被攻击的身份。
	if got := loginStatus(t, h, "victim@rpicx.test", "StrongPass123!", "10.9.9.9"); got != http.StatusTooManyRequests {
		t.Fatalf("跨 IP 喷洒未被账号维度封顶: status=%d want 429", got)
	}
	// 锁定不得传染其他账号（同 IP 的正常用户仍可登录）。
	if got := loginStatus(t, h, "other@rpicx.test", "StrongPass123!", "10.9.0.1"); got != http.StatusOK {
		t.Fatalf("其他账号被误锁: status=%d want 200", got)
	}
}

// 单 IP 的暴力尝试仍要按原口径封顶（防止把 IP 维度判空）。
func TestLoginLockoutStillAppliesWithinOneSourceIP(t *testing.T) {
	h := newAuthHandler(t)
	rec := postJSON(t, h.Register, map[string]string{"email": "solo@rpicx.test", "password": "StrongPass123!"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status=%d", rec.Code)
	}
	for i := 0; i < 5; i++ {
		if got := loginStatus(t, h, "solo@rpicx.test", "WrongPass123!", "10.8.0.1"); got != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错误口令 status=%d want 401", i+1, got)
		}
	}
	if got := loginStatus(t, h, "solo@rpicx.test", "StrongPass123!", "10.8.0.1"); got != http.StatusTooManyRequests {
		t.Fatalf("同 IP 连错 5 次后应锁定: status=%d want 429", got)
	}
}
