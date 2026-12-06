package handler

import "testing"

// B1 回归：媒体响应的 Content-Type 只能来自入库 MIME（内容魔数判定），
// 绝不能由请求路径的扩展名推导——否则上传「GIF 魔数 + HTML/JS 尾巴」并命名 x.html
// 即可在站点同源上以 text/html 执行脚本（存储型 XSS）。
func TestSafeServeContentTypeNeverTrustsExtension(t *testing.T) {
	cases := []struct {
		name         string
		storedMIME   string
		serveKey     string
		wantType     string
		wantDownload bool
	}{
		{
			name:         "polyglot html 后缀必须降级为下载",
			storedMIME:   "image/gif",
			serveKey:     "u1/2026-10-02/abc.html",
			wantType:     "image/gif",
			wantDownload: false,
		},
		{
			name:         "入库 MIME 不可识别时强制下载",
			storedMIME:   "text/html",
			serveKey:     "u1/2026-10-02/abc.html",
			wantType:     "application/octet-stream",
			wantDownload: true,
		},
		{
			name:         "空 MIME 一律下载",
			storedMIME:   "",
			serveKey:     "u1/2026-10-02/abc.svg",
			wantType:     "application/octet-stream",
			wantDownload: true,
		},
		{
			name:         "正常图片内联",
			storedMIME:   "image/png",
			serveKey:     "u1/2026-10-02/abc.png",
			wantType:     "image/png",
			wantDownload: false,
		},
		{
			name:         "视频内联",
			storedMIME:   "video/mp4",
			serveKey:     "u1/2026-10-02/abc.mp4",
			wantType:     "video/mp4",
			wantDownload: false,
		},
		{
			name:         "伪装成 mp4 后缀但入库判为 html",
			storedMIME:   "text/html",
			serveKey:     "u1/2026-10-02/abc.mp4",
			wantType:     "application/octet-stream",
			wantDownload: true,
		},
		{
			name:         "派生缩略图固定类型",
			storedMIME:   "",
			serveKey:     "u1/2026-10-02/abc.derived/thumb.jpg",
			wantType:     "image/jpeg",
			wantDownload: false,
		},
		{
			name:         "HLS 清单与分片",
			storedMIME:   "",
			serveKey:     "u1/2026-10-02/abc.derived/hls/index.m3u8",
			wantType:     "application/vnd.apple.mpegurl",
			wantDownload: false,
		},
		{
			name:         "javascript 后缀不可内联",
			storedMIME:   "text/javascript",
			serveKey:     "u1/2026-10-02/abc.js",
			wantType:     "application/octet-stream",
			wantDownload: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotDownload := safeServeContentType(tc.storedMIME, tc.serveKey)
			if gotType != tc.wantType {
				t.Fatalf("Content-Type=%q，期望 %q", gotType, tc.wantType)
			}
			if gotDownload != tc.wantDownload {
				t.Fatalf("forceDownload=%v，期望 %v", gotDownload, tc.wantDownload)
			}
			// 任何情况下都不得把 HTML/JS 作为可执行类型内联下发。
			if gotType == "text/html" || gotType == "text/javascript" || gotType == "application/xhtml+xml" {
				t.Fatalf("媒体路由仍在内联下发可执行类型：%q", gotType)
			}
		})
	}
}
