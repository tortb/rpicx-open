package audit

import "testing"

// SanitizeQuery 决定访问日志里能不能留下 query string。/api/v1/events/assets 是全仓唯一
// 允许把 access_token 放在查询串的路径，一旦漏打码就等于把有效令牌写进长期留存的日志表。
func TestSanitizeQueryMasksCredentialShapedParams(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"空值原样返回", "", ""},
		{"普通参数保留", "limit=20&prefix=a/b", "limit=20&prefix=a/b"},
		{"access_token 打码", "access_token=***", "access_token=[REDACTED]"},
		{"token 打码", "format=json&token=***&x=1", "format=json&token=[REDACTED]&x=1"},
		{"api_key 打码", "api_key=rpicx_abcdefghijklmnop", "api_key=[REDACTED]"},
		{"signature 形态值打码", "sig=-----BEGIN%20PRIVATE%20KEY-----", "sig=[REDACTED]"},
		{"无值参数保留", "flag", "flag"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SanitizeQuery(c.in); got != c.want {
				t.Fatalf("SanitizeQuery(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// 身份证号与手机号属于 PII：即使出现在查询串里也必须做部分遮蔽，与 detail 脱敏同一口径。
func TestSanitizeQueryMasksPII(t *testing.T) {
	if got := SanitizeQuery("q=110101199003070000"); got != "q=110**********0000" {
		t.Fatalf("id card not masked: %q", got)
	}
	if got := SanitizeQuery("mobile=13800000000"); got != "mobile=138****0000" {
		t.Fatalf("mobile not masked: %q", got)
	}
}
