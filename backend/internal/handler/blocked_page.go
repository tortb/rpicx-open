package handler

import (
	"html"
	"net/http"
	"os"
	"strings"
	"sync"
)

// BlockedReason 拦截原因。不同原因给出不同文案——尤其域名暂停≠内容违规，
// 混用会误导无辜的域名所有者（Spec 02 三）。
type BlockedReason int

const (
	// BlockedGeneric 无法归类时的兜底（仍返回可读页面而非裸状态码）。
	BlockedGeneric BlockedReason = iota
	// BlockedContentRejected 资源级审核未通过（audit_status = rejected/blocked）。
	BlockedContentRejected
	// BlockedContentBanned 命中管理员/自动审核的 URL 封禁（url_bans）。
	BlockedContentBanned
	// BlockedDomainSuspended 自定义域名被暂停/删除中——原因与内容无关。
	BlockedDomainSuspended
)

// blockedPage 一份预生成的静态拦截页（HTML 字节）。在配置确定后一次性生成并缓存，
// 请求路径只做 map 查表 + Write，不每次动态渲染（Spec 02 三 的性能要求）。
type blockedPage struct {
	title string
	body  []byte
}

// blockedPages 按原因缓存预生成页面；未配置时在 init 里用默认申诉联系方式生成。
// 后台联系渠道变更会重写它，因此读写都要过 blockedPagesMu。
var (
	blockedPagesMu sync.RWMutex
	blockedPages   = map[BlockedReason]blockedPage{}
)

// blockAppealContact 申诉入口联系方式（邮箱或链接），由 main 从环境变量注入。
var blockAppealContact = ""

// AppealContact 拦截页上的一条申诉入口，来自 Spec 13 后台配置的启用联系渠道。
type AppealContact struct {
	Label string
	Href  string
}

// blockedAppealContacts 后台配置的申诉入口；为空时回落到 blockAppealContact。
var blockedAppealContacts []AppealContact

// SetBlockedPageConfig 注入申诉联系方式并（重新）预生成所有拦截页。
// 传空值时回退到占位联系方式，保证页面始终可用。
func SetBlockedPageConfig(contact string) {
	blockedPagesMu.Lock()
	defer blockedPagesMu.Unlock()
	blockAppealContact = strings.TrimSpace(contact)
	if blockAppealContact == "" {
		blockAppealContact = os.Getenv("BLOCKED_APPEAL_CONTACT")
	}
	if blockAppealContact == "" {
		blockAppealContact = "support@example.com"
	}
	rebuildBlockedPages()
}

// SetBlockedAppealContacts 用后台联系渠道替换申诉入口并立即重生成拦截页：拦截页仍是
// 预生成的静态字节（Spec 02 三），只是随站点配置变更刷新一次，不在请求路径渲染。
// 只接受 mailto:/https:：siteinfo 侧已按平台校验过，这里是第二道防线，
// 保证管理员即便填入 javascript:/data: 也不会出现在可点击的 href 里。
func SetBlockedAppealContacts(contacts []AppealContact) {
	var kept []AppealContact
	for _, c := range contacts {
		href := strings.TrimSpace(c.Href)
		if !strings.HasPrefix(href, "mailto:") && !strings.HasPrefix(href, "https:") {
			continue
		}
		label := strings.TrimSpace(c.Label)
		if label == "" {
			label = strings.TrimPrefix(href, "mailto:")
		}
		kept = append(kept, AppealContact{Label: label, Href: href})
	}
	blockedPagesMu.Lock()
	defer blockedPagesMu.Unlock()
	blockedAppealContacts = kept
	rebuildBlockedPages()
}

// rebuildBlockedPages 重新生成四个预生成页面；调用方必须持有 blockedPagesMu 写锁。
func rebuildBlockedPages() {
	blockedPages = map[BlockedReason]blockedPage{
		BlockedGeneric: {
			title: "访问被拒绝",
			body:  renderBlockedPage("访问被拒绝", "抱歉，当前请求无法完成。", "如果你认为这是误判，欢迎与我们联系。"),
		},
		BlockedContentRejected: {
			title: "内容不可访问",
			body:  renderBlockedPage("内容不可访问", "该内容因违反社区规范已被限制访问。", "若你确信内容并无违规，可提交申诉，我们会尽快复核。"),
		},
		BlockedContentBanned: {
			title: "内容已被限制",
			body:  renderBlockedPage("内容已被限制", "该内容因违反平台规范已被限制访问。", "若你对处理结果有异议，可提交申诉，我们会尽快复核。"),
		},
		BlockedDomainSuspended: {
			title: "域名当前不可用",
			body:  renderBlockedPage("域名当前不可用", "该域名当前不可用，请稍后再试。", "如果你是该域名的所有者，可联系我们了解详情。"),
		},
	}
}

func init() { SetBlockedPageConfig("") }

// WriteBlockedPage 返回 403 + 对应的静态拦截页。替换原先的裸 403，
// 既减少用户困惑，也不暴露具体违规细节（避免提示如何规避）。
func WriteBlockedPage(w http.ResponseWriter, reason BlockedReason) {
	blockedPagesMu.RLock()
	page, ok := blockedPages[reason]
	if !ok {
		page = blockedPages[BlockedGeneric]
	}
	blockedPagesMu.RUnlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 拦截结论可能随申诉/解除变化，禁止 intermediary 长期缓存。
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write(page.body)
}

// renderBlockedPage 生成一页轻量、无外部依赖的静态 HTML。
func renderBlockedPage(title, message, hint string) []byte {
	safeTitle := html.EscapeString(title)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<meta name=\"robots\" content=\"noindex\">\n")
	b.WriteString("<title>" + safeTitle + "</title>\n")
	b.WriteString("<style>")
	b.WriteString("body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;")
	b.WriteString("background:#0f1115;color:#e6e8eb;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Helvetica Neue',Arial,'PingFang SC','Microsoft YaHei',sans-serif;}")
	b.WriteString(".card{max-width:32rem;margin:1.5rem;padding:2rem;background:#171a21;border:1px solid #262b36;border-radius:14px;text-align:center;}")
	b.WriteString("h1{margin:0 0 .75rem;font-size:1.25rem;}")
	b.WriteString("p{margin:.4rem 0;line-height:1.7;color:#a9b0bd;font-size:.95rem;}")
	b.WriteString(".appeal{margin-top:1.25rem;padding-top:1.25rem;border-top:1px solid #262b36;font-size:.9rem;color:#8b93a1;}")
	b.WriteString(".appeal a{color:#6aa6ff;text-decoration:none;word-break:break-all;}")
	b.WriteString(".langs{margin-top:1rem;padding-top:.75rem;border-top:1px solid #262b36;font-size:.85rem;}")
	b.WriteString(".langs a{color:#6aa6ff;text-decoration:none;}")
	b.WriteString("</style>\n</head>\n<body>\n<main class=\"card\">\n")
	b.WriteString("<h1>" + safeTitle + "</h1>\n")
	b.WriteString("<p>" + html.EscapeString(message) + "</p>\n")
	b.WriteString("<div class=\"appeal\">" + html.EscapeString(hint) + appealBlock() + "</div>\n")
	b.WriteString(blockedLocaleNav())
	b.WriteString("</main>\n</body>\n</html>\n")
	return []byte(b.String())
}

// blockedLocaleNav 语言入口（Spec 17 六）：本页由后端直出、不含脚本，也无法替主站写 cookie，
// 因此入口只能是最朴素的链接——每个链接指向主站的 ?lang=<locale>，主站 middleware 收到后
// 写入 rpicx-locale cookie 并回到原路径。FRONTEND_BASE_URL 未配置时整块不渲染，
// 避免出现 href 为空的坏链接；页面正文仍是简体中文（Spec 13 已记录的偏离）。
func blockedLocaleNav() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_BASE_URL")), "/")
	if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
		return ""
	}
	// 语言名一律用该语言自身的写法，不做翻译：切换入口在任何界面语言下都该认得出。
	labels := []struct{ code, label string }{
		{"zh-CN", "简体中文"},
		{"zh-TW", "繁體中文（台灣）"},
		{"en", "English"},
		{"fr", "Français"},
	}
	var b strings.Builder
	b.WriteString(`<nav class="langs" aria-label="Language">`)
	for i, l := range labels {
		if i > 0 {
			b.WriteString(`<span aria-hidden="true"> · </span>`)
		}
		b.WriteString(`<a href="` + html.EscapeString(base) + "/?lang=" + l.code + `">` +
			html.EscapeString(l.label) + "</a>")
	}
	b.WriteString("</nav>\n")
	return b.String()
}

// appealBlock 申诉区块：后台配了渠道就逐个列出口，否则用环境变量注入的兜底联系方式。
func appealBlock() string {
	if len(blockedAppealContacts) == 0 {
		safe := html.EscapeString(blockAppealContact)
		return "<br>申诉联系方式：<a href=\"mailto:" + safe + "\">" + safe + "</a>"
	}
	var b strings.Builder
	b.WriteString("<br>申诉联系方式：")
	for i, c := range blockedAppealContacts {
		if i > 0 {
			b.WriteString("、")
		}
		b.WriteString("<a href=\"" + html.EscapeString(c.Href) + "\" rel=\"noopener noreferrer\">" +
			html.EscapeString(c.Label) + "</a>")
	}
	return b.String()
}
