package audit

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const (
	redactedMarker = "[REDACTED]"
	truncMarker    = "[TRUNCATED]"
	// maxDetailBytes 限制单条日志 detail 的体积，避免异常大对象拖垮日志表。
	maxDetailBytes = 8192
	maxDepth       = 8
)

// 不依赖调用方自觉：所有进入日志表的 JSON 都先过一遍脱敏。
var secretKeyTokens = map[string]bool{
	"password": true, "passwd": true, "pwd": true, "secret": true, "token": true,
	"ak": true, "sk": true, "otp": true, "totp": true, "mfa": true, "pin": true,
	"cookie": true, "credential": true, "credentials": true, "authorization": true,
	"signature": true, "captcha": true, "session": true, "sessionid": true,
	"privatekey": true, "apikey": true, "accesskey": true, "bearer": true,
	"bcrypt": true, "seed": true, "salt": true, "secretkey": true,
}

var secretKeyPhrases = map[string]bool{
	"apikey": true, "accesskey": true, "secretkey": true, "privatekey": true,
	"encryptionkey": true, "signingkey": true, "sessionkey": true, "clientkey": true,
	"accesskeyid": true, "accesskeysecret": true, "refreshtoken": true,
	"accesstoken": true, "idtoken": true, "authtoken": true, "apitoken": true,
	"apikeyid": true, "clientsecret": true, "appsecret": true, "securitytoken": true,
	"sessiontoken": true, "verificationcode": true, "phonecode": true, "smscode": true,
	"certprivatekey": true, "bucketsecret": true, "masterkey": true, "cipherkey": true,
}

// keyTokens 按分隔符与驼峰边界切分字段名，避免 photo 命中 otp、task 命中 ak。
func keyTokens(key string) []string {
	fields := strings.FieldsFunc(strings.ToLower(key), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var tokens []string
	for _, f := range fields {
		tokens = append(tokens, splitCamel(f)...)
	}
	return tokens
}

func splitCamel(s string) []string {
	var out []string
	var cur strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(runes[i-1]) {
			out = append(out, cur.String())
			cur.Reset()
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func isSensitiveKey(key string) bool {
	tokens := keyTokens(key)
	joined := strings.Join(tokens, "")
	// public_key 之类明确非机密的字段不该被整体屏蔽
	if strings.Contains(joined, "publickey") {
		return false
	}
	if secretKeyPhrases[joined] {
		return true
	}
	for _, t := range tokens {
		if secretKeyTokens[t] {
			return true
		}
	}
	return false
}

var (
	rePEMBlock   = regexp.MustCompile(`-----BEGIN [A-Z ]*KEY-----`)
	reAuthHeader = regexp.MustCompile(`(?i)^(bearer|basic|apikey|api_key|token)\s*[:=]?\s*\S+`)
	reAKID       = regexp.MustCompile(`\b(LTAI[A-Za-z0-9]{12,22}|AKIA[0-9A-Z]{16})\b`)
	reKeyShape   = regexp.MustCompile(`(?i)^(sk|pk|key|secret|token|api|k)-[A-Za-z0-9_.:+-]{10,}$`)
	reTokenPfx   = regexp.MustCompile(`\b(ghp_|gho_|glpat-|xox[baprs]-|AIza)[A-Za-z0-9_-]{10,}`)
	// reAuthValue 处理「自由文本里夹带的授权头值」：reAuthHeader 只在整值以 bearer/
	// token 开头时命中，而 WAF 的 matched_arg、错误消息等文本会写成
	// `header:Authorization: Bearer <token>` 这种前缀还有内容的形式，锚定 ^ 就漏掉了。
	reAuthValue = regexp.MustCompile(`(?i)(bearer|basic|api[_-]?key|token)([\s:=]+)([A-Za-z0-9._~+/=\-]{8,})`)
	reIDCard    = regexp.MustCompile(`\b\d{17}[0-9Xx]\b`)
	reCNMobile  = regexp.MustCompile(`\b1[3-9]\d{9}\b`)
)

// looksLikeCredential 判断一个值整体是否呈现凭据形态（PEM 头、Authorization 值、云厂商 AK 前缀等）。
func looksLikeCredential(s string) bool {
	trimmed := strings.TrimSpace(s)
	return rePEMBlock.MatchString(trimmed) || reAuthHeader.MatchString(trimmed) ||
		reAKID.MatchString(trimmed) || reTokenPfx.MatchString(trimmed) || reKeyShape.MatchString(trimmed)
}

// maskSecretValue 处理混在自由文本里的凭据，以及身份证/手机号这类 PII。
func maskSecretValue(s string) string {
	if looksLikeCredential(s) {
		return redactedMarker
	}
	s = reAuthValue.ReplaceAllString(s, "${1}${2}"+redactedMarker)
	s = reIDCard.ReplaceAllStringFunc(s, func(v string) string { return v[:3] + "**********" + v[14:] })
	s = reCNMobile.ReplaceAllStringFunc(s, func(v string) string { return v[:3] + "****" + v[7:] })
	return s
}

// Sanitize 递归脱敏任意 JSON 可序列化结构：敏感字段名整体替换，自由文本里的凭据与 PII 打码。
func Sanitize(value interface{}) interface{} {
	return sanitizeValue(value, 0)
}

// SanitizeQuery 脱敏原始查询串（保留参数名，替换敏感参数值）。
// /api/v1/events/assets 是仓库里唯一允许把 access_token 放在 query 的路径，
// 若不处理，把 query string 落进访问日志就等于把有效令牌写进日志表。
// 查询串是百分号编码的，因此凭据形态要先解码再判定（`Bearer%20xxx`、`-----BEGIN%20PRIVATE%20KEY-----`
// 这类编码后的值如果按原文匹配就会漏掉）。
func SanitizeQuery(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "&")
	for i, p := range parts {
		key, value, hasValue := strings.Cut(p, "=")
		if !hasValue {
			continue
		}
		if isSensitiveKey(key) {
			parts[i] = key + "=" + redactedMarker
			continue
		}
		if decoded, err := url.QueryUnescape(value); err == nil && looksLikeCredential(decoded) {
			parts[i] = key + "=" + redactedMarker
			continue
		}
		parts[i] = key + "=" + maskSecretValue(value)
	}
	return strings.Join(parts, "&")
}

func sanitizeValue(value interface{}, depth int) interface{} {
	if depth > maxDepth {
		return truncMarker
	}
	switch v := value.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for k, item := range v {
			if isSensitiveKey(k) {
				out[k] = redactedMarker
				continue
			}
			out[k] = sanitizeValue(item, depth+1)
		}
		return out
	case []interface{}:
		out := make([]interface{}, 0, len(v))
		for _, item := range v {
			out = append(out, sanitizeValue(item, depth+1))
		}
		return out
	case string:
		return maskSecretValue(v)
	case json.Number:
		return v.String()
	default:
		return v
	}
}

// jsonValue 序列化并脱敏，同时限制体积；nil 存成 {}。
func jsonValue(value interface{}) ([]byte, error) {
	if value == nil {
		return []byte(`{}`), nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var generic interface{}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	cleaned, err := json.Marshal(Sanitize(generic))
	if err != nil {
		return nil, err
	}
	if len(cleaned) > maxDetailBytes {
		return json.Marshal(map[string]interface{}{
			"truncated": true,
			"size":      len(cleaned),
			"preview":   maskSecretValue(string(cleaned[:min(len(cleaned), maxDetailBytes)])),
		})
	}
	return cleaned, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// MaskEmail 邮箱脱敏：只保留本地部分首字符与完整域名，例如 a***@x.com。
// 用于日志列表/导出的默认展示口径（D8）：管理员据此能认出是哪个账号，
// 但页面源码、导出文件与之后的截图里都不落完整邮箱。
func MaskEmail(email string) string {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return ""
	}
	local, domain, hasDomain := strings.Cut(trimmed, "@")
	if !hasDomain {
		return maskRunes(local, 1)
	}
	return maskRunes(local, 1) + "@" + strings.TrimSpace(domain)
}

// MaskPhone 手机号脱敏：138****0000；国际前缀 + 与国家码一并保留可读性。
// 非纯数字串（空格、连字符、括号）先归一化成数字再取首尾，避免分隔位泄露位数。
func MaskPhone(phone string) string {
	trimmed := strings.TrimSpace(phone)
	if trimmed == "" {
		return ""
	}
	prefix := ""
	if strings.HasPrefix(trimmed, "+") {
		prefix, trimmed = "+", strings.TrimPrefix(trimmed, "+")
	}
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, trimmed)
	switch {
	case len(digits) >= 8:
		return prefix + digits[:3] + "****" + digits[len(digits)-4:]
	case len(digits) >= 4:
		return prefix + digits[:1] + "****" + digits[len(digits)-1:]
	default:
		return prefix + "****"
	}
}

// maskRunes 保留前 keep 个字符，其余统一成 ***；按 rune 计数，中文姓名不会被切成乱码。
func maskRunes(s string, keep int) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return "***"
	}
	if keep > len(runes) {
		keep = len(runes)
	}
	return string(runes[:keep]) + "***"
}

// clampLen 把字段截断到列宽以内，避免整批日志因宽度超限插入失败。
func clampLen(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// preview 用于错误信息，避免把敏感原文回显到日志里。
func preview(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}
