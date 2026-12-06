package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func writeBlocked(t *testing.T, reason BlockedReason) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	WriteBlockedPage(rec, reason)
	return rec.Code, rec.Body.String()
}

// 拦截页的申诉入口来自后台联系渠道：只接受 mailto:/https:，其余协议一律丢弃；
// 标签按 HTML 转义输出（管理员输入不能变成可执行脚本）。
func TestBlockedPageAppealContacts(t *testing.T) {
	t.Cleanup(func() {
		SetBlockedAppealContacts(nil)
		SetBlockedPageConfig("")
	})
	SetBlockedPageConfig("envonly@example.com")
	SetBlockedAppealContacts([]AppealContact{
		{Label: "邮箱", Href: "mailto:contact@example.com"},
		{Label: "Telegram", Href: "https://t.me/rpicx"},
		{Label: "脚本协议", Href: "javascript:alert(1)"},
		{Label: "data 协议", Href: "data:text/html,<script>alert(1)</script>"},
		{Label: "明文 http", Href: "http://rpicx.example/"},
		{Label: "", Href: "mailto:anon@example.com"},
		{Label: `<img src=x onerror=alert(1)>`, Href: "https://rpicx.example/contact"},
	})

	code, body := writeBlocked(t, BlockedContentRejected)
	if code != http.StatusForbidden {
		t.Fatalf("状态码 = %d，期望 403", code)
	}
	for _, want := range []string{
		`href="mailto:contact@example.com"`,
		`href="https://t.me/rpicx"`,
		">anon@example.com</a>",
		`href="https://rpicx.example/contact"`,
		`&lt;img src=x onerror=alert(1)&gt;`,
		`rel="noopener noreferrer"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("拦截页缺少 %s", want)
		}
	}
	for _, ban := range []string{
		"javascript:",
		"data:text/html",
		"<img src=x",
		"envonly@example.com",
	} {
		if strings.Contains(body, ban) {
			t.Errorf("拦截页出现了不应存在的内容 %q", ban)
		}
	}
	// 被拒的 http 链接只能以转义后的文本消失，不能以任何 href 形式出现。
	if strings.Contains(body, `href="http://`) {
		t.Error("非 https 链接进入了 href")
	}
}

// 后台没有配任何 error_pages 渠道时，回落到环境变量注入的兜底联系方式。
func TestBlockedPageFallsBackToEnvContact(t *testing.T) {
	t.Cleanup(func() {
		SetBlockedAppealContacts(nil)
		SetBlockedPageConfig("")
	})
	SetBlockedAppealContacts(nil)
	SetBlockedPageConfig("appeals@example.com")

	_, body := writeBlocked(t, BlockedDomainSuspended)
	if !strings.Contains(body, `href="mailto:appeals@example.com"`) {
		t.Fatalf("未配置渠道时未回落到兜底联系方式：%s", body)
	}
	if strings.Contains(body, "contact@example.com") {
		t.Error("清空渠道后仍残留上一次的申诉入口")
	}
}

// 四种原因各自保留独立文案（域名暂停 ≠ 内容违规），且都是可读 HTML 而非裸状态码。
func TestBlockedPagesPerReason(t *testing.T) {
	cases := []struct {
		reason BlockedReason
		title  string
	}{
		{BlockedGeneric, "访问被拒绝"},
		{BlockedContentRejected, "内容不可访问"},
		{BlockedContentBanned, "内容已被限制"},
		{BlockedDomainSuspended, "域名当前不可用"},
	}
	for _, tc := range cases {
		code, body := writeBlocked(t, tc.reason)
		if code != http.StatusForbidden {
			t.Fatalf("%v 状态码 = %d", tc.reason, code)
		}
		if !strings.Contains(body, "<h1>"+tc.title+"</h1>") {
			t.Errorf("%v 缺少标题 %q", tc.reason, tc.title)
		}
		if strings.Contains(body, "该内容因违反") && tc.reason == BlockedDomainSuspended {
			t.Errorf("域名暂停页面误用了内容违规文案")
		}
	}
}
