package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// S-27 回归：NODE_AGENT_SECRET 仍为模板/文档里的占位口令时，内部端点必须 fail-closed。
// 原实现只要求「与占位值相等」即放行 —— 全集群共享一个可猜测口令，等同于无鉴权：
// 拿到口令者可调用 WAF 事件 / URL 封禁等内部接口污染边缘策略。
func TestRequireNodeAgentSecretRejectsPlaceholder(t *testing.T) {
	for _, placeholder := range []string{"change-me", "Change-Me", " changeme ", "secret"} {
		t.Setenv("NODE_AGENT_SECRET", placeholder)
		handler := RequireNodeAgentSecret(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatalf("placeholder secret must never reach the handler (%q)", placeholder)
		}))
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/internal/waf-events", nil)
		request.Header.Set("X-Agent-Secret", placeholder)
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusServiceUnavailable {
			t.Fatalf("placeholder secret %q: status = %d, want 503", placeholder, recorder.Code)
		}
	}
}

// 强随机口令仍按原语义工作：匹配放行、不匹配 401、缺失 401、未配置 503。
func TestRequireNodeAgentSecretStillEnablesWithStrongSecret(t *testing.T) {
	t.Setenv("NODE_AGENT_SECRET", "Kx9pQzm2vTl4wYb7rNd0aJcVeGhSfUiO")
	handler := RequireNodeAgentSecret(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/internal/url-bans", nil)
	request.Header.Set("X-Agent-Secret", "Kx9pQzm2vTl4wYb7rNd0aJcVeGhSfUiO")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("correct secret: status = %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/v1/internal/url-bans", nil)
	request.Header.Set("X-Agent-Secret", "Kx9pQzm2vTl4wYb7rNd0aJcVeGhSfUiP")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret: status = %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/internal/url-bans", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("missing header: status = %d", recorder.Code)
	}

	t.Setenv("NODE_AGENT_SECRET", "")
	recorder = httptest.NewRecorder()
	handler = RequireNodeAgentSecret(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/internal/waf-events", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("unset secret: status = %d", recorder.Code)
	}
}
