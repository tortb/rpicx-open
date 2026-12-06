package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

type RefererPolicy struct {
	Allow          []string
	Deny           []string
	RequireReferer bool
}

func RefererGuard(policy RefererPolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.Header.Get("Referer")
		if value == "" {
			if policy.RequireReferer {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		host := refererHost(value)
		for _, denied := range policy.Deny {
			if strings.EqualFold(host, denied) || strings.HasSuffix(host, "."+denied) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		if len(policy.Allow) > 0 {
			allowed := false
			for _, item := range policy.Allow {
				if strings.EqualFold(host, item) || strings.HasSuffix(host, "."+item) {
					allowed = true
					break
				}
			}
			if !allowed {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func refererHost(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
