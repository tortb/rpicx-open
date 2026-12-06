package middleware

import (
	"net/http"
	"strings"
)

type SecurityHeadersConfig struct {
	AllowedOrigins []string
	MaxBodyBytes   int64
	HSTS           bool
}

func SecurityHeaders(cfg SecurityHeadersConfig, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(cfg.AllowedOrigins))
	for _, origin := range cfg.AllowedOrigins {
		if value := strings.TrimSpace(origin); value != "" {
			allowed[value] = struct{}{}
		}
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = 100 << 20
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if _, ok := allowed[origin]; !ok {
				writeJSONError(w, http.StatusForbidden, "origin is not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			// 自定义头都要在预检里放行：CSRF 双提交与「必须经 Web」校验依赖
			// X-CSRF-Token / X-Requested-With，实况照片上传依赖 X-Client-Batch-ID /
			// X-Content-Identifier（信息项加固）。
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-CSRF-Token, X-Requested-With, X-Client-Batch-ID, X-Content-Identifier, Tus-Resumable, Upload-Length, Upload-Offset, Upload-Metadata")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			// 浏览器跨域默认只能读取少量简单响应头；TUS 依赖 Location / Upload-Offset
			// 完成分片上传与断点续传，必须显式暴露给前端。
			w.Header().Set("Access-Control-Expose-Headers", "Location, Upload-Offset, Tus-Resumable")
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if cfg.HSTS {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		next.ServeHTTP(w, r)
	})
}
