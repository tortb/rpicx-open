package mail

import (
	"fmt"
	"html"
)

// Spec 09：邮件模板按收件人语言渲染。HTML 骨架共用，正文取自 locale.go 的文案目录。
// 各模板函数首个参数为 Locale；调用方按 users.preferred_language 解析后传入。

func shell(inner string) string {
	return `<!DOCTYPE html>
<html><head><meta charset="utf-8"></head>
<body style="font-family:-apple-system,BlinkMacSystemFont,'SF Pro','PingFang SC',system-ui,sans-serif;max-width:480px;margin:0 auto;padding:40px 20px;background:#fff;color:#1d1d1f">
  <div style="text-align:center;margin-bottom:32px">
    <div style="font-size:20px;font-weight:700;letter-spacing:-0.02em">rpicx-open</div>
  </div>
` + inner + `
</body></html>`
}

func card(inner string) string {
	return `  <div style="background:#f5f5f7;border-radius:20px;padding:32px 24px">` + inner + `</div>`
}

func footer(text string) string {
	return `  <p style="font-size:12px;color:#aeaeb2;text-align:center;margin-top:32px">` + text + `</p>`
}

func badge(color, symbol string) string {
	return `<div style="text-align:center"><div style="display:inline-flex;align-items:center;justify-content:center;width:56px;height:56px;border-radius:50%;background:` + color + `;margin-bottom:20px"><span style="font-size:28px;color:#fff">` + symbol + `</span></div></div>`
}

// LogExportDone 日志导出完成邮件模板。
func LogExportDone(loc Locale, fileName string, rowCount int64, expiresAt string) string {
	c := copyFor(loc)
	inner := badge("#0071e3", "↓") +
		`<h2 style="font-size:20px;font-weight:600;margin:0 0 12px;text-align:center">` + c.ExportDoneTitle + `</h2>` +
		`<p style="font-size:15px;color:#6e6e73;margin:0 0 24px;text-align:center">` +
		fmt.Sprintf(c.ExportDoneIntroFmt, rowCount) + `</p>` +
		`<table style="width:100%;border-collapse:collapse;font-size:14px;text-align:left">` +
		row(c.FileLabel, html.EscapeString(fileName), false) +
		row(c.ExpiresLabel, html.EscapeString(expiresAt), true) +
		`</table>` +
		`<p style="font-size:14px;color:#6e6e73;margin:16px 0 0;text-align:center">` +
		fmt.Sprintf(c.ExportDoneExpiryFmt, html.EscapeString(expiresAt)) + `</p>`
	return shell(card(inner) + footer(c.ExportDoneFooter))
}

// AssetBlocked 违规内容通知模板。
func AssetBlocked(loc Locale, fileName, reason string) string {
	c := copyFor(loc)
	inner := badge("#ff3b30", "!") +
		`<h2 style="font-size:20px;font-weight:600;margin:0 0 12px;text-align:center">` + c.BlockTitle + `</h2>` +
		`<p style="font-size:15px;color:#6e6e73;margin:0 0 24px;text-align:center">` + c.BlockIntro + `</p>` +
		`<table style="width:100%;border-collapse:collapse;font-size:14px;text-align:left">` +
		row(c.FileLabel, fileName, false) +
		row(c.ReasonLabel, reason, false) +
		`</table>`
	return shell(card(inner) + footer(c.BlockFooter))
}

// VerificationCode 注册/登录验证码邮件模板。
func VerificationCode(loc Locale, code string) string {
	c := copyFor(loc)
	inner := `<div style="text-align:center">` +
		`<p style="font-size:15px;color:#6e6e73;margin:0 0 8px">` + c.VerifyTitle + `</p>` +
		`<p style="font-size:36px;font-weight:700;letter-spacing:0.15em;color:#1d1d1f;margin:0">` + code + `</p>` +
		`<p style="font-size:13px;color:#6e6e73;margin:16px 0 0">` + c.VerifyNote + `</p>` +
		`</div>`
	return shell(card(inner) + footer(c.VerifyIgnore))
}

func row(label, value string, emphasize bool) string {
	valueStyle := "text-align:right;padding:8px 0;color:#1d1d1f;font-weight:500"
	if emphasize {
		valueStyle = "text-align:right;padding:8px 0;color:#1d1d1f;font-weight:600;font-size:18px"
	}
	return `<tr><td style="padding:8px 0;color:#6e6e73">` + label + `</td><td style="` + valueStyle + `">` + value + `</td></tr>`
}

// ---- 主题行 ----

func LogExportDoneSubject(loc Locale, fileName string) string {
	return fmt.Sprintf(copyFor(loc).SubjectExportDoneFmt, fileName)
}

func AssetBlockedSubject(loc Locale, fileName string) string {
	return fmt.Sprintf(copyFor(loc).SubjectBlockFmt, fileName)
}
func VerificationSubject(loc Locale) string {
	return copyFor(loc).SubjectVerify
}
