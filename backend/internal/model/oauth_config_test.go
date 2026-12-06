package model

import (
	"encoding/json"
	"testing"
)

// TestOAuthConfigJSONDecode 防止回归：OAuthConfig 缺少 json 标签会导致管理后台
// 保存时 client_id / redirect_url 字段丢失（曾导致配置保存为空、运行时刷新失败）。
func TestOAuthConfigJSONDecode(t *testing.T) {
	body := `{"provider":"github","client_id":"abc123","redirect_url":"https://example.com/api/v1/auth/oauth/github/callback","enabled":true}`
	var c OAuthConfig
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatal(err)
	}
	if c.ClientID != "abc123" {
		t.Fatalf("client_id = %q", c.ClientID)
	}
	if c.RedirectURL != "https://example.com/api/v1/auth/oauth/github/callback" {
		t.Fatalf("redirect_url = %q", c.RedirectURL)
	}
	if !c.Enabled {
		t.Fatal("enabled = false")
	}
}
