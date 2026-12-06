package siteinfo

import (
	"errors"
	"reflect"
	"testing"
)

// TestDetect 覆盖"粘贴即识别"的各类输入：邮箱、平台 URL、@handle、纯数字、微信号与
// 自定义 https 链接；同时锁定危险协议（javascript:/data:）不得被识别为 custom_link。
func TestDetect(t *testing.T) {
	cases := []struct {
		name         string
		input        string
		wantPlatform string
		wantValue    string
		wantURL      string
		wantAmbig    bool
		wantAlts     []string
		wantErr      error
	}{
		{
			name: "裸邮箱", input: "User.Name+Tag@Example.COM",
			wantPlatform: PlatformEmail, wantValue: "user.name+tag@example.com",
			wantURL: "mailto:user.name+tag@example.com",
		},
		{
			name: "mailto 前缀邮箱", input: "mailto:USER@example.com",
			wantPlatform: PlatformEmail, wantValue: "user@example.com",
			wantURL: "mailto:user@example.com",
		},
		{
			name: "mailto 后内容非法", input: "mailto:not-an-email",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "B 站空间链接", input: "https://space.bilibili.com/12345678",
			wantPlatform: PlatformBilibili, wantValue: "12345678",
			wantURL: "https://space.bilibili.com/12345678",
		},
		{
			// www. 前缀在归一化时剥掉，因此 www.space.bilibili.com 与 space.bilibili.com 同义；
			// 规范化结果统一回到预设宿主，避免把带 www 的别名当成未知链接。
			name: "B 站空间链接（带 www 与尾斜杠）", input: "https://www.space.bilibili.com/12345678/",
			wantPlatform: PlatformBilibili, wantValue: "12345678",
			wantURL: "https://space.bilibili.com/12345678",
		},
		{
			name: "B 站空间链接非数字", input: "https://space.bilibili.com/abc",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "b23.tv 短链", input: "https://b23.tv/BV1xx411c7mD",
			wantPlatform: PlatformBilibili, wantValue: "BV1xx411c7mD",
			wantURL: "https://b23.tv/BV1xx411c7mD",
		},
		{
			name: "@name 视为 Telegram 但存在 X 歧义", input: "@durov",
			wantPlatform: PlatformTelegram, wantValue: "durov",
			wantURL: "https://t.me/durov", wantAmbig: true, wantAlts: []string{PlatformX},
		},
		{
			name: "@超长 name 不再歧义（超出 X 用户名上限）", input: "@long_telegram_name_2",
			wantPlatform: PlatformTelegram, wantValue: "long_telegram_name_2",
			wantURL: "https://t.me/long_telegram_name_2",
		},
		{
			name: "@后长度不足", input: "@abc",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "t.me 链接", input: "https://t.me/durov",
			wantPlatform: PlatformTelegram, wantValue: "durov",
			wantURL: "https://t.me/durov",
		},
		{
			name: "telegram.me 链接归一化到 t.me", input: "https://telegram.me/durov",
			wantPlatform: PlatformTelegram, wantValue: "durov",
			wantURL: "https://t.me/durov",
		},
		{
			name: "t.me 无路径", input: "https://t.me/",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "x.com 链接", input: "https://x.com/jack",
			wantPlatform: PlatformX, wantValue: "jack", wantURL: "https://x.com/jack",
		},
		{
			name: "twitter.com 归一化到 x.com", input: "https://twitter.com/jack",
			wantPlatform: PlatformX, wantValue: "jack", wantURL: "https://x.com/jack",
		},
		{
			name: "x.com 无路径", input: "https://x.com/",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "YouTube @handle 链接", input: "https://www.youtube.com/@SomeHandle",
			wantPlatform: PlatformYouTube, wantValue: "SomeHandle",
			wantURL: "https://www.youtube.com/@SomeHandle",
		},
		{
			name: "YouTube 裸域名 @handle", input: "youtube.com/@SomeHandle",
			wantPlatform: PlatformYouTube, wantValue: "SomeHandle",
			wantURL: "https://www.youtube.com/@SomeHandle",
		},
		{
			name: "YouTube channel 链接", input: "https://www.youtube.com/channel/UCabc123",
			wantPlatform: PlatformYouTube, wantValue: "UCabc123",
			wantURL: "https://www.youtube.com/channel/UCabc123",
		},
		{
			name: "YouTube /c/ 链接", input: "https://youtube.com/c/SomeName",
			wantPlatform: PlatformYouTube, wantValue: "SomeName",
			wantURL: "https://www.youtube.com/c/SomeName",
		},
		{
			name: "youtu.be 短链", input: "https://youtu.be/dQw4w9WgXcQ",
			wantPlatform: PlatformYouTube, wantValue: "dQw4w9WgXcQ",
			wantURL: "https://youtu.be/dQw4w9WgXcQ",
		},
		{
			name: "YouTube 频道路径缺 id", input: "https://www.youtube.com/channel/",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "微信号形态", input: "contact_us-2024",
			wantPlatform: PlatformWeChat, wantValue: "contact_us-2024",
		},
		{
			name: "纯数字默认按 QQ 处理但提示 B 站歧义", input: "123456789",
			wantPlatform: PlatformQQ, wantValue: "123456789",
			wantAmbig: true, wantAlts: []string{PlatformBilibili},
		},
		{
			name: "自定义 https 链接", input: "https://example.com/contact?lang=zh#top",
			wantPlatform: PlatformCustomLink, wantValue: "https://example.com/contact?lang=zh#top",
			wantURL: "https://example.com/contact?lang=zh#top",
		},
		{
			name: "javascript 协议必须拒绝且不得识别为 custom_link", input: "javascript:alert(1)",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "data 协议必须拒绝且不得识别为 custom_link", input: "data:text/plain;base64,aGVsbG8=",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "乱码输入", input: "hello world",
			wantErr: ErrUnableToDetect,
		},
		{
			name: "空输入", input: "   ",
			wantErr: ErrUnableToDetect,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Detect(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Detect(%q) err = %v, want %v", tc.input, err, tc.wantErr)
				}
				if got.Platform == PlatformCustomLink {
					t.Fatalf("危险/非法输入被识别为 custom_link: %q -> %+v", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Detect(%q) unexpected err = %v", tc.input, err)
			}
			if got.Platform != tc.wantPlatform || got.Value != tc.wantValue || got.CanonicalURL != tc.wantURL {
				t.Fatalf("Detect(%q) = %+v, want platform=%q value=%q url=%q",
					tc.input, got, tc.wantPlatform, tc.wantValue, tc.wantURL)
			}
			if got.Ambiguous != tc.wantAmbig {
				t.Fatalf("Detect(%q).Ambiguous = %v, want %v", tc.input, got.Ambiguous, tc.wantAmbig)
			}
			if !reflect.DeepEqual(got.Alternatives, tc.wantAlts) {
				t.Fatalf("Detect(%q).Alternatives = %v, want %v", tc.input, got.Alternatives, tc.wantAlts)
			}
		})
	}
}

// TestNormalizeChannel 锁定保存渠道时的规范化与拒绝规则（与 Detect 共用同一套平台规则）。
func TestNormalizeChannel(t *testing.T) {
	cases := []struct {
		name          string
		platform      string
		value         string
		wantValue     string
		wantCanonical string
		wantErr       error
	}{
		{
			name: "email 规范化小写", platform: PlatformEmail, value: "User@Example.COM",
			wantValue: "user@example.com", wantCanonical: "mailto:user@example.com",
		},
		{
			name: "email 去掉 mailto 前缀", platform: PlatformEmail, value: "mailto:user@example.com",
			wantValue: "user@example.com", wantCanonical: "mailto:user@example.com",
		},
		{
			name: "email 非法", platform: PlatformEmail, value: "not-an-email",
			wantErr: ErrInvalidValue,
		},
		{
			name: "telegram 去掉 @ 前缀", platform: PlatformTelegram, value: "@SomeChannel",
			wantValue: "SomeChannel", wantCanonical: "https://t.me/SomeChannel",
		},
		{
			name: "telegram 接受 t.me/value", platform: PlatformTelegram, value: "t.me/somechannel",
			wantValue: "somechannel", wantCanonical: "https://t.me/somechannel",
		},
		{
			name: "telegram 用户名过短", platform: PlatformTelegram, value: "ab",
			wantErr: ErrInvalidValue,
		},
		{
			name: "telegram 用户名以数字开头", platform: PlatformTelegram, value: "1234567",
			wantErr: ErrInvalidValue,
		},
		{
			name: "x 去掉 @ 前缀", platform: PlatformX, value: "@SomeName",
			wantValue: "SomeName", wantCanonical: "https://x.com/SomeName",
		},
		{
			name: "x 接受 www.twitter.com 前缀", platform: PlatformX, value: "www.twitter.com/jack",
			wantValue: "jack", wantCanonical: "https://x.com/jack",
		},
		{
			name: "x 名字超过 15 字符必须拒绝", platform: PlatformX, value: "abcdefghijklmnopqrstu",
			wantErr: ErrInvalidValue,
		},
		{
			name: "youtube @handle", platform: PlatformYouTube, value: "@HandleName",
			wantValue: "HandleName", wantCanonical: "https://www.youtube.com/@HandleName",
		},
		{
			name: "youtube channel 链接", platform: PlatformYouTube, value: "https://www.youtube.com/channel/UCabc123",
			wantValue: "UCabc123", wantCanonical: "https://www.youtube.com/channel/UCabc123",
		},
		{
			name: "youtube youtu.be 链接", platform: PlatformYouTube, value: "https://youtu.be/dQw4",
			wantValue: "dQw4", wantCanonical: "https://youtu.be/dQw4",
		},
		{
			name: "youtube 拒绝非平台宿主", platform: PlatformYouTube, value: "https://vimeo.com/handle",
			wantErr: ErrUnsupportedHost,
		},
		{
			name: "custom_link https 通过", platform: PlatformCustomLink, value: "https://example.com/x",
			wantValue: "https://example.com/x", wantCanonical: "https://example.com/x",
		},
		{
			name: "custom_link http 必须拒绝", platform: PlatformCustomLink, value: "http://example.com",
			wantErr: ErrInvalidScheme,
		},
		{
			name: "custom_link javascript 协议拒绝", platform: PlatformCustomLink, value: "javascript:alert(1)",
			wantErr: ErrInvalidValue,
		},
		{
			name: "bilibili 数字 uid", platform: PlatformBilibili, value: "123456",
			wantValue: "123456", wantCanonical: "https://space.bilibili.com/123456",
		},
		{
			name: "bilibili 无 scheme 空间地址", platform: PlatformBilibili, value: "space.bilibili.com/654321",
			wantValue: "654321", wantCanonical: "https://space.bilibili.com/654321",
		},
		{
			name: "bilibili 带 scheme 空间地址", platform: PlatformBilibili, value: "https://space.bilibili.com/654321",
			wantValue: "654321", wantCanonical: "https://space.bilibili.com/654321",
		},
		{
			name: "bilibili b23.tv 短码", platform: PlatformBilibili, value: "b23.tv/BV1xx411c7mD",
			wantValue: "BV1xx411c7mD", wantCanonical: "https://b23.tv/BV1xx411c7mD",
		},
		{
			name: "bilibili 非数字必须拒绝", platform: PlatformBilibili, value: "abc",
			wantErr: ErrInvalidValue,
		},
		{
			name: "qq 纯数字", platform: PlatformQQ, value: "123456789",
			wantValue: "123456789",
		},
		{
			name: "qq 非数字拒绝", platform: PlatformQQ, value: "abc",
			wantErr: ErrInvalidValue,
		},
		{
			name: "wechat 微信号", platform: PlatformWeChat, value: "contact_us-2024",
			wantValue: "contact_us-2024",
		},
		{
			name: "wechat 过短拒绝", platform: PlatformWeChat, value: "ab",
			wantErr: ErrInvalidValue,
		},
		{
			name: "qr_only 允许空值", platform: PlatformQROnly, value: "",
			wantValue: "", wantCanonical: "",
		},
		{
			name: "未知平台", platform: "myspace", value: "x",
			wantErr: ErrUnknownPlatform,
		},
		{
			name: "非 qr_only 空值拒绝", platform: PlatformEmail, value: "",
			wantErr: ErrEmptyValue,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value, canonical, err := NormalizeChannel(tc.platform, tc.value)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("NormalizeChannel(%q,%q) err = %v, want %v", tc.platform, tc.value, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeChannel(%q,%q) unexpected err = %v", tc.platform, tc.value, err)
			}
			if value != tc.wantValue || canonical != tc.wantCanonical {
				t.Fatalf("NormalizeChannel(%q,%q) = (%q,%q), want (%q,%q)",
					tc.platform, tc.value, value, canonical, tc.wantValue, tc.wantCanonical)
			}
		})
	}
}

func TestExtractDigits(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"京公网安备 11010502030123号", "11010502030123"},
		{"粤ICP备12345号-6", "123456"},
		{"no digits here", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ExtractDigits(tc.in); got != tc.want {
			t.Fatalf("ExtractDigits(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildPoliceURL(t *testing.T) {
	cases := []struct {
		name     string
		template string
		number   string
		want     string
	}{
		{
			name:     "正常替换",
			template: DefaultPoliceLinkTemplate,
			number:   "京公网安备 11010502030123号",
			want:     "https://beian.mps.gov.cn/#/query/webSearch?code=11010502030123",
		},
		{
			name:     "模板缺少 {code} 返回空",
			template: "https://beian.mps.gov.cn/query",
			number:   "京公网安备 11010502030123号",
			want:     "",
		},
		{
			name:     "号码没有数字返回空",
			template: DefaultPoliceLinkTemplate,
			number:   "京公网安备号",
			want:     "",
		},
		{
			name:     "模板与号码均为空",
			template: "",
			number:   "",
			want:     "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildPoliceURL(tc.template, tc.number); got != tc.want {
				t.Fatalf("BuildPoliceURL(%q,%q) = %q, want %q", tc.template, tc.number, got, tc.want)
			}
		})
	}
}

func TestSanitizeHosts(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "去 scheme/端口/www 并去重",
			in: []string{
				"HTTPS://WWW.Example.COM:443/path",
				"example.com",
				"sub.example.com:443",
				"www.example.com",
				"  ",
				"Example.COM",
			},
			want: []string{"example.com", "sub.example.com"},
		},
		{
			name: "带非默认端口时按 URL 主机名解析",
			in:   []string{"https://api.example.com:8443/v1"},
			want: []string{"api.example.com"},
		},
		{
			name: "全空输入",
			in:   []string{"", "   "},
			want: []string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeHosts(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SanitizeHosts(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestI18NGetFallsBackToDefaultLocale(t *testing.T) {
	m := I18N{LocaleZhCN: "默认文案", LocaleEN: "English"}
	if got := m.Get(LocaleEN); got != "English" {
		t.Fatalf("Get(en) = %q", got)
	}
	if got := m.Get(LocaleFR); got != "默认文案" {
		t.Fatalf("Get(fr) 应回落到默认语言，实际 %q", got)
	}
	if got := m.Get(LocaleZhTW); got != "默认文案" {
		t.Fatalf("Get(zh-TW) 应回落到默认语言，实际 %q", got)
	}
}
