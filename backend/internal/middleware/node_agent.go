package middleware

import (
	"crypto/subtle"
	"log"
	"net/http"
	"os"
	"strings"
)

// weakNodeAgentSecrets 是模板/文档里出现过的示例口令。生产沿用这些值时，内部端点
// 实际上等于无鉴权：任何能访问到该路径的人都能猜到（S-27 / A2）。
// 这里选择 fail-closed 而不是放行并告警——宁可让节点上报失败并被运维立刻发现，
// 也不能让「全集群共享一个可猜测口令」静默运行。
var weakNodeAgentSecrets = map[string]bool{"change-me": true, "changeme": true, "change_me": true, "secret": true, "node-agent-secret": true}

// RequireNodeAgentSecret 校验节点 Agent 上报请求。使用请求头 X-Agent-Secret 与
// 环境变量 NODE_AGENT_SECRET 做恒定时间比对。环境变量未配置时返回 503（功能未启用）。
func RequireNodeAgentSecret(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := strings.TrimSpace(os.Getenv("NODE_AGENT_SECRET"))
		if expected == "" {
			http.Error(w, "node agent endpoint disabled: NODE_AGENT_SECRET not set", http.StatusServiceUnavailable)
			return
		}
		if weakNodeAgentSecrets[strings.ToLower(expected)] {
			log.Printf("ERROR: NODE_AGENT_SECRET 是占位口令，内部端点已按 fail-closed 停用（请为每个节点配置独立强随机密钥）")
			http.Error(w, "node agent endpoint disabled: NODE_AGENT_SECRET is a placeholder value", http.StatusServiceUnavailable)
			return
		}
		provided := strings.TrimSpace(r.Header.Get("X-Agent-Secret"))
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
