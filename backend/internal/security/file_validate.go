package security

import (
	"bytes"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
)

var (
	ErrInvalidFile = errors.New("file content does not match an allowed media type")
	ErrSVGRejected = errors.New("SVG uploads are not allowed")
)

// activeContentExtensions 是媒体上传明确拒绝的“可执行/主动内容”后缀。
// Object Key 的扩展名已改为由 MIME 推导，这里再拒绝一层，避免原始文件名
// 进入下载名、日志或未来任何按文件名落盘的路径。
var activeContentExtensions = map[string]bool{
	"php": true, "php3": true, "php4": true, "php5": true, "php7": true, "php8": true,
	"phtml": true, "pht": true, "phar": true, "inc": true,
	"jsp": true, "jspx": true, "asp": true, "aspx": true, "cer": true,
	"cgi": true, "pl": true, "py": true, "rb": true,
	"sh": true, "bash": true, "zsh": true,
	"exe": true, "dll": true, "com": true, "bat": true, "cmd": true, "ps1": true, "vbs": true, "wasm": true,
	"js": true, "mjs": true, "html": true, "htm": true, "xhtml": true,
	"svg": true, "xml": true,
}

func hasActiveContentExtension(filename string) bool {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	return activeContentExtensions[ext]
}

type FileInfo struct {
	Filename  string
	MediaType string
	MIMEType  string
}

func ValidateMediaFile(filename, declaredType string, data []byte) (FileInfo, error) {
	cleanName := SanitizeFilename(filename)
	if strings.EqualFold(filepath.Ext(cleanName), ".svg") || looksLikeSVG(data) {
		return FileInfo{}, ErrSVGRejected
	}
	if hasActiveContentExtension(cleanName) {
		return FileInfo{}, ErrInvalidFile
	}
	mimeType, mediaType, ok := detectMedia(data)
	if !ok {
		return FileInfo{}, ErrInvalidFile
	}
	return FileInfo{Filename: cleanName, MediaType: mediaType, MIMEType: mimeType}, nil
}

// looksLikeSVG 判断文件内容是否真的是 SVG：仅检查开头（跳过 UTF-8 BOM 与
// 前导空白）是否以 <svg、<?xml 或 <!DOCTYPE 开头。禁止在整个文件中搜索
// "<svg" 子串——PNG 等二进制文件的 XMP/JUMBF 元数据中常包含该文本，会误伤
// 合法图片导致上传被拒。
func looksLikeSVG(data []byte) bool {
	head := data
	if len(head) >= 3 && bytes.Equal(head[:3], []byte{0xEF, 0xBB, 0xBF}) {
		head = head[3:]
	}
	head = bytes.TrimLeft(head, " \t\r\n")
	for _, prefix := range [][]byte{
		[]byte("<svg"),
		[]byte("<?xml"),
		[]byte("<!DOCTYPE svg"),
		[]byte("<!doctype svg"),
	} {
		if bytes.HasPrefix(head, prefix) {
			return true
		}
	}
	return false
}

func SanitizeFilename(filename string) string {
	filename = filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	var builder strings.Builder
	for _, r := range filename {
		if r == '/' || unicode.IsControl(r) {
			continue
		}
		builder.WriteRune(r)
	}
	filename = strings.TrimSpace(builder.String())
	if filename == "" || filename == "." || filename == ".." {
		return "upload"
	}
	return filename
}

func detectMedia(data []byte) (string, string, bool) {
	if len(data) >= 3 && bytes.Equal(data[:3], []byte{0xff, 0xd8, 0xff}) {
		return "image/jpeg", "image", true
	}
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png", "image", true
	}
	if len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))) {
		return "image/gif", "image", true
	}
	if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		brand := string(data[8:12])
		if brand == "heic" || brand == "heix" || brand == "hevc" || brand == "hevx" || brand == "mif1" {
			return "image/heic", "image", true
		}
		if brand == "qt  " {
			return "video/quicktime", "video", true
		}
		return "video/mp4", "video", true
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return "video/webm", "video", true
	}
	if detected := http.DetectContentType(data); strings.HasPrefix(detected, "image/") {
		return detected, "image", true
	}
	return "", "", false
}
