// Package siteinfo 实现 Spec 13：站点公示信息（联系我们 / 页脚备案 / 协议政策 / 资质公示）。
// 本文件负责联系渠道的平台预设、粘贴识别与规范化/校验——服务端是唯一事实来源，
// 后台的"粘贴即识别"与保存时的校验都走这里，避免前端各写一份规则。
package siteinfo

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
)

// 支持的语言与默认语言（与前端 public/locales 目录、users.preferred_language 约束一致）。
const (
	LocaleZhCN    = "zh-CN"
	LocaleZhTW    = "zh-TW"
	LocaleEN      = "en"
	LocaleFR      = "fr"
	DefaultLocale = LocaleZhCN
)

var Locales = []string{LocaleZhCN, LocaleZhTW, LocaleEN, LocaleFR}

// 联系渠道平台。custom_link 为自定义 https 链接，qr_only 为仅二维码（无链接）。
const (
	PlatformEmail      = "email"
	PlatformBilibili   = "bilibili"
	PlatformWeChat     = "wechat"
	PlatformQQ         = "qq"
	PlatformTelegram   = "telegram"
	PlatformX          = "x"
	PlatformYouTube    = "youtube"
	PlatformCustomLink = "custom_link"
	PlatformQROnly     = "qr_only"
)

// 渠道展示位置。
const (
	ShowOnContactPage = "contact_page"
	ShowOnFooter      = "footer"
	ShowOnErrorPages  = "error_pages"
)

var ValidShowOn = []string{ShowOnContactPage, ShowOnFooter, ShowOnErrorPages}

var (
	ErrUnknownPlatform = errors.New("unknown platform")
	ErrEmptyValue      = errors.New("value is required")
	ErrInvalidValue    = errors.New("invalid value for platform")
	ErrInvalidScheme   = errors.New("only https links are allowed")
	ErrUnsupportedHost = errors.New("link host does not match the platform")
	ErrUnableToDetect  = errors.New("unable to detect platform from input")
)

// I18N 是按语言存储的文本（缺语言时前端按「当前语言 → 默认语言 → 平台预设」回落）。
type I18N map[string]string

func (m I18N) Get(locale string) string {
	if v := m[locale]; v != "" {
		return v
	}
	return m[DefaultLocale]
}

// PlatformPreset 描述一个内置平台：默认名称/说明（四语）、新增时的建议可见语言、主要形态。
type PlatformPreset struct {
	ID               string   `json:"id"`
	TitleI18N        I18N     `json:"title_i18n"`
	DescriptionI18N  I18N     `json:"description_i18n"`
	SuggestedLocales []string `json:"suggested_locales"` // 空 = 所有语言
	HasLink          bool     `json:"has_link"`
	SupportsValue    bool     `json:"supports_value"` // 是否以账号/邮箱/号码为主体
}

func i18nMap(zhCN, zhTW, en, fr string) I18N {
	return I18N{LocaleZhCN: zhCN, LocaleZhTW: zhTW, LocaleEN: en, LocaleFR: fr}
}

var presets = []PlatformPreset{
	{
		ID:        PlatformEmail,
		TitleI18N: i18nMap("邮箱", "電子郵件", "Email", "E-mail"),
		DescriptionI18N: i18nMap(
			"", "", "Write to us by email.", "Écrivez-nous par e-mail."),
		HasLink: true, SupportsValue: true,
	},
	{
		ID:        PlatformBilibili,
		TitleI18N: i18nMap("哔哩哔哩", "嗶哩嗶哩", "Bilibili", "Bilibili"),
		DescriptionI18N: i18nMap(
			"", "", "Our Bilibili space.", "Notre espace Bilibili."),
		SuggestedLocales: []string{LocaleZhCN, LocaleZhTW},
		HasLink:          true, SupportsValue: true,
	},
	{
		ID:        PlatformWeChat,
		TitleI18N: i18nMap("微信", "微信", "WeChat", "WeChat"),
		DescriptionI18N: i18nMap(
			"扫码添加，或搜索微信号。", "掃碼新增，或搜尋微信號。",
			"Scan the QR code or search the ID.", "Scannez le code QR ou cherchez l'identifiant."),
		SuggestedLocales: []string{LocaleZhCN, LocaleZhTW},
		HasLink:          false, SupportsValue: true,
	},
	{
		ID:        PlatformQQ,
		TitleI18N: i18nMap("QQ", "QQ", "QQ", "QQ"),
		DescriptionI18N: i18nMap(
			"添加好友或群聊。", "新增好友或群組。",
			"Add us on QQ.", "Ajoutez-nous sur QQ."),
		SuggestedLocales: []string{LocaleZhCN, LocaleZhTW},
		HasLink:          false, SupportsValue: true,
	},
	{
		ID:        PlatformTelegram,
		TitleI18N: i18nMap("Telegram", "Telegram", "Telegram", "Telegram"),
		DescriptionI18N: i18nMap(
			"通过 Telegram 联系我们。", "透過 Telegram 聯絡我們。",
			"Reach us on Telegram.", "Contactez-nous sur Telegram."),
		HasLink: true, SupportsValue: true,
	},
	{
		ID:        PlatformX,
		TitleI18N: i18nMap("X", "X", "X", "X"),
		DescriptionI18N: i18nMap(
			"在 X 上关注我们。", "在 X 上關注我們。",
			"Follow us on X.", "Suivez-nous sur X."),
		HasLink: true, SupportsValue: true,
	},
	{
		ID:        PlatformYouTube,
		TitleI18N: i18nMap("YouTube", "YouTube", "YouTube", "YouTube"),
		DescriptionI18N: i18nMap(
			"我们的 YouTube 频道。", "我們的 YouTube 頻道。",
			"Our YouTube channel.", "Notre chaîne YouTube."),
		HasLink: true, SupportsValue: true,
	},
	{
		ID:              PlatformCustomLink,
		TitleI18N:       i18nMap("链接", "連結", "Link", "Lien"),
		DescriptionI18N: i18nMap("", "", "", ""),
		HasLink:         true, SupportsValue: false,
	},
	{
		ID:        PlatformQROnly,
		TitleI18N: i18nMap("二维码", "二維碼", "QR code", "Code QR"),
		DescriptionI18N: i18nMap(
			"扫码查看。", "掃碼查看。", "Scan the QR code.", "Scannez le code QR."),
		HasLink: false, SupportsValue: false,
	},
}

// Presets 返回内置平台预设（后台用于下拉、默认文案与图标选择）。
func Presets() []PlatformPreset {
	out := make([]PlatformPreset, len(presets))
	copy(out, presets)
	return out
}

func Preset(id string) (PlatformPreset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return PlatformPreset{}, false
}

// Detection 是"粘贴即识别"的结果。Ambiguous 为 true 时（例如 @name 可能是 Telegram 或 X、
// 纯数字可能是 QQ 或 B 站 uid），Alternatives 给出其它候选平台，由管理员确认后再保存。
type Detection struct {
	Platform     string   `json:"platform"`
	Value        string   `json:"value"`
	CanonicalURL string   `json:"canonical_url"`
	Ambiguous    bool     `json:"ambiguous"`
	Alternatives []string `json:"alternatives"`
}

var (
	emailRe    = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	handleRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`) // Telegram 用户名
	xHandleRe  = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)         // X 用户名
	wechatRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_\-]{5,19}$`)
	digitsRe   = regexp.MustCompile(`^[0-9]{4,12}$`)
	ytHandleRe = regexp.MustCompile(`^@?[\-A-Za-z0-9_.]{3,60}$`)
)

// Detect 解析管理员粘贴的任意内容，判断平台、提取账号并给出规范化链接。
// 只做格式识别，不对输入的 URL 发起任何网络请求（避免 SSRF）。
func Detect(input string) (Detection, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return Detection{}, ErrUnableToDetect
	}
	lower := strings.ToLower(raw)

	// mailto: 前缀或裸邮箱
	if strings.HasPrefix(lower, "mailto:") {
		addr := strings.TrimSpace(raw[len("mailto:"):])
		if emailRe.MatchString(addr) {
			return Detection{Platform: PlatformEmail, Value: strings.ToLower(addr), CanonicalURL: "mailto:" + strings.ToLower(addr)}, nil
		}
		return Detection{}, ErrUnableToDetect
	}
	if emailRe.MatchString(raw) {
		addr := strings.ToLower(raw)
		return Detection{Platform: PlatformEmail, Value: addr, CanonicalURL: "mailto:" + addr}, nil
	}

	// URL（带 scheme 或裸域名）
	if u, ok := parseMaybeURL(raw); ok {
		return detectFromURL(u)
	}

	// @handle：Telegram / X 存在歧义
	if strings.HasPrefix(raw, "@") {
		h := strings.TrimPrefix(raw, "@")
		if handleRe.MatchString(h) {
			d := Detection{Platform: PlatformTelegram, Value: h, CanonicalURL: "https://t.me/" + h}
			if xHandleRe.MatchString(h) {
				d.Ambiguous = true
				d.Alternatives = []string{PlatformX}
			}
			return d, nil
		}
		return Detection{}, ErrUnableToDetect
	}

	// 纯数字：QQ 号/群号 与 B 站 uid 存在歧义，默认按 QQ 处理
	if digitsRe.MatchString(raw) {
		return Detection{Platform: PlatformQQ, Value: raw, Ambiguous: true, Alternatives: []string{PlatformBilibili}}, nil
	}

	// 微信号形态（字母开头，可含下划线/减号）
	if wechatRe.MatchString(raw) {
		return Detection{Platform: PlatformWeChat, Value: raw}, nil
	}

	return Detection{}, ErrUnableToDetect
}

func parseMaybeURL(raw string) (*url.URL, bool) {
	candidate := raw
	if !strings.Contains(raw, "://") {
		if !strings.Contains(raw, ".") || strings.ContainsAny(raw, " \t") {
			return nil, false
		}
		candidate = "https://" + raw
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" {
		return nil, false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, false
	}
	return u, true
}

func normalizeHost(host string) string {
	return strings.TrimPrefix(strings.ToLower(host), "www.")
}

func detectFromURL(u *url.URL) (Detection, error) {
	host := normalizeHost(u.Host)
	path := strings.Trim(u.Path, "/")
	segments := strings.Split(path, "/")

	switch host {
	case "space.bilibili.com":
		if len(segments) > 0 && digitsRe.MatchString(segments[0]) {
			return Detection{Platform: PlatformBilibili, Value: segments[0], CanonicalURL: "https://space.bilibili.com/" + segments[0]}, nil
		}
		return Detection{}, ErrUnableToDetect
	case "b23.tv":
		if path == "" {
			return Detection{}, ErrUnableToDetect
		}
		return Detection{Platform: PlatformBilibili, Value: path, CanonicalURL: "https://b23.tv/" + path}, nil
	case "t.me", "telegram.me":
		if path != "" && segments[0] != "" {
			return Detection{Platform: PlatformTelegram, Value: segments[0], CanonicalURL: "https://t.me/" + segments[0]}, nil
		}
		return Detection{}, ErrUnableToDetect
	case "x.com", "twitter.com":
		if path != "" {
			return Detection{Platform: PlatformX, Value: segments[0], CanonicalURL: "https://x.com/" + segments[0]}, nil
		}
		return Detection{}, ErrUnableToDetect
	case "youtube.com", "m.youtube.com", "music.youtube.com":
		if path == "" {
			return Detection{}, ErrUnableToDetect
		}
		switch segments[0] {
		case "channel", "c", "user":
			if len(segments) < 2 {
				return Detection{}, ErrUnableToDetect
			}
			return Detection{Platform: PlatformYouTube, Value: segments[1], CanonicalURL: "https://www.youtube.com/" + strings.Join(segments[:2], "/")}, nil
		default:
			if strings.HasPrefix(segments[0], "@") && ytHandleRe.MatchString(strings.TrimPrefix(segments[0], "@")) {
				return Detection{Platform: PlatformYouTube, Value: strings.TrimPrefix(segments[0], "@"), CanonicalURL: "https://www.youtube.com/" + segments[0]}, nil
			}
		}
		return Detection{}, ErrUnableToDetect
	case "youtu.be":
		if path != "" {
			return Detection{Platform: PlatformYouTube, Value: segments[0], CanonicalURL: "https://youtu.be/" + segments[0]}, nil
		}
		return Detection{}, ErrUnableToDetect
	}

	// 其余 https 链接按自定义链接处理（仍需通过 https 校验）。
	if u.Scheme != "https" {
		return Detection{}, ErrInvalidScheme
	}
	return Detection{Platform: PlatformCustomLink, Value: u.String(), CanonicalURL: u.String()}, nil
}

// NormalizeChannel 按平台校验 value 并产出规范化结果（保存渠道与识别结果复用同一套规则）。
// 返回 (规范化后的 value, canonical_url)。custom_link 的 value 即链接本身。
func NormalizeChannel(platform, value string) (string, string, error) {
	value = strings.TrimSpace(value)
	if _, ok := Preset(platform); !ok {
		return "", "", ErrUnknownPlatform
	}
	if value == "" {
		if platform == PlatformQROnly {
			return "", "", nil
		}
		return "", "", ErrEmptyValue
	}

	switch platform {
	case PlatformEmail:
		addr := strings.TrimSpace(value)
		if strings.HasPrefix(strings.ToLower(addr), "mailto:") {
			addr = addr[len("mailto:"):]
		}
		if !emailRe.MatchString(addr) {
			return "", "", ErrInvalidValue
		}
		addr = strings.ToLower(addr)
		return addr, "mailto:" + addr, nil

	case PlatformTelegram:
		name := strings.TrimPrefix(strings.TrimSpace(value), "@")
		if strings.HasPrefix(strings.ToLower(name), "t.me/") {
			name = name[len("t.me/"):]
		}
		if !handleRe.MatchString(name) {
			return "", "", ErrInvalidValue
		}
		return name, "https://t.me/" + name, nil

	case PlatformX:
		name := strings.TrimPrefix(strings.TrimSpace(value), "@")
		lower := strings.ToLower(name)
		for _, prefix := range []string{"x.com/", "twitter.com/", "www.x.com/", "www.twitter.com/"} {
			if strings.HasPrefix(lower, prefix) {
				name = name[len(prefix):]
				break
			}
		}
		if !xHandleRe.MatchString(name) {
			return "", "", ErrInvalidValue
		}
		return name, "https://x.com/" + name, nil

	case PlatformYouTube:
		return normalizeYouTube(value)

	case PlatformBilibili:
		v := strings.TrimSpace(value)
		lower := strings.ToLower(v)
		if strings.HasPrefix(lower, "space.bilibili.com/") {
			v = v[len("space.bilibili.com/"):]
		}
		if strings.HasPrefix(lower, "https://space.bilibili.com/") {
			// 上面的前缀已覆盖无 scheme 形式；这里兜底带 scheme 的输入。
			u, err := url.Parse(v)
			if err == nil {
				v = strings.Trim(u.Path, "/")
			}
		}
		if digitsRe.MatchString(v) {
			return v, "https://space.bilibili.com/" + v, nil
		}
		if strings.HasPrefix(lower, "b23.tv/") {
			code := v[len("b23.tv/"):]
			if code == "" || strings.ContainsAny(code, "/ ") {
				return "", "", ErrInvalidValue
			}
			return code, "https://b23.tv/" + code, nil
		}
		return "", "", ErrInvalidValue

	case PlatformWeChat:
		if !wechatRe.MatchString(value) {
			return "", "", ErrInvalidValue
		}
		return value, "", nil

	case PlatformQQ:
		if !digitsRe.MatchString(value) {
			return "", "", ErrInvalidValue
		}
		return value, "", nil

	case PlatformQROnly:
		return value, "", nil

	case PlatformCustomLink:
		canonical, err := ValidateHTTPSLink(value)
		if err != nil {
			return "", "", err
		}
		return canonical, canonical, nil
	}
	return "", "", ErrUnknownPlatform
}

// ValidateHTTPSLink 校验自定义链接/链接模板：仅允许 https，拒绝 javascript:/data: 等协议。
func ValidateHTTPSLink(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", ErrInvalidValue
	}
	if u.Scheme != "https" {
		return "", ErrInvalidScheme
	}
	return u.String(), nil
}

func normalizeYouTube(value string) (string, string, error) {
	v := strings.TrimSpace(value)
	lower := strings.ToLower(v)
	for _, prefix := range []string{"www.youtube.com/", "m.youtube.com/", "youtube.com/", "youtu.be/"} {
		if strings.HasPrefix(lower, prefix) {
			return normalizeYouTubeURL("https://" + v)
		}
	}
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		return normalizeYouTubeURL(v)
	}
	if strings.HasPrefix(v, "@") && ytHandleRe.MatchString(strings.TrimPrefix(v, "@")) {
		return strings.TrimPrefix(v, "@"), "https://www.youtube.com/" + v, nil
	}
	return "", "", ErrInvalidValue
}

func normalizeYouTubeURL(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", ErrInvalidValue
	}
	switch normalizeHost(u.Host) {
	case "youtu.be":
		id := strings.Trim(u.Path, "/")
		if id == "" {
			return "", "", ErrInvalidValue
		}
		return id, "https://youtu.be/" + id, nil
	case "youtube.com", "m.youtube.com":
	default:
		return "", "", ErrUnsupportedHost
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return "", "", ErrInvalidValue
	}
	switch segments[0] {
	case "channel", "c", "user":
		if len(segments) < 2 {
			return "", "", ErrInvalidValue
		}
		return segments[1], fmt.Sprintf("https://www.youtube.com/%s/%s", segments[0], segments[1]), nil
	default:
		if strings.HasPrefix(segments[0], "@") && ytHandleRe.MatchString(strings.TrimPrefix(segments[0], "@")) {
			return strings.TrimPrefix(segments[0], "@"), "https://www.youtube.com/" + segments[0], nil
		}
	}
	return "", "", ErrInvalidValue
}

// ExtractDigits 提取备案号中的数字部分（用于公安备案跳转的 {code}）。
func ExtractDigits(number string) string {
	var b strings.Builder
	for _, r := range number {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// BuildPoliceURL 用后台配置的链接模板与备案号生成跳转地址；模板不含 {code} 或号码无数字时返回空。
func BuildPoliceURL(template, number string) string {
	code := ExtractDigits(number)
	if code == "" || !strings.Contains(template, "{code}") {
		return ""
	}
	replaced := strings.ReplaceAll(template, "{code}", code)
	if _, err := url.Parse(replaced); err != nil {
		return ""
	}
	return replaced
}

// ValidLocales 过滤出受支持的语言代码。
func ValidLocales(list []string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, l := range list {
		l = strings.TrimSpace(l)
		if !seen[l] {
			for _, supported := range Locales {
				if supported == l {
					out = append(out, l)
					seen[l] = true
					break
				}
			}
		}
	}
	return out
}

// ValidShowOnList 过滤出受支持的展示位置。
func ValidShowOnList(list []string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, s := range list {
		s = strings.TrimSpace(s)
		for _, valid := range ValidShowOn {
			if valid == s && !seen[s] {
				out = append(out, s)
				seen[s] = true
			}
		}
	}
	return out
}

// SanitizeHosts 规范化备案展示主机名：去掉 scheme/路径/端口，转小写。
func SanitizeHosts(list []string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, h := range list {
		h = strings.TrimSpace(strings.ToLower(h))
		if h == "" {
			continue
		}
		if strings.Contains(h, "://") {
			if u, err := url.Parse(h); err == nil {
				h = u.Hostname()
			}
		}
		h = strings.TrimSuffix(h, ":443")
		h = strings.TrimSuffix(h, "/")
		h = normalizeHost(h)
		if h != "" && !seen[h] {
			out = append(out, h)
			seen[h] = true
		}
	}
	return out
}

// validateEmail 供测试与后台输入复用（net/mail 对宽松格式的兜底校验）。
func validateEmail(addr string) bool {
	if _, err := mail.ParseAddress(addr); err != nil {
		return false
	}
	return emailRe.MatchString(addr)
}
