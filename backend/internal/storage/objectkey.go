package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidFilename = errors.New("invalid filename")
	// extPattern 只允许字母数字扩展名（≤10 字符），防止注入特殊字符。
	extPattern = regexp.MustCompile(`^[a-zA-Z0-9]{1,10}$`)
	// slugPattern 只允许小写字母数字与连字符（用于项目 slug 前缀）。
	slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
)

// SanitizeFilename 校验并净化用户提供的文件名：
//   - 只取 basename，拒绝路径分隔符 / \ 与 NUL 等控制字符
//   - 拒绝空名与超长文件名
//
// 返回净化后的纯文件名（不含路径）。
func SanitizeFilename(filename string) (string, error) {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return "", ErrInvalidFilename
	}
	if strings.ContainsAny(filename, "/\\") {
		return "", ErrInvalidFilename
	}
	if strings.ContainsRune(filename, '\x00') {
		return "", ErrInvalidFilename
	}
	if len([]rune(filename)) > 255 {
		return "", ErrInvalidFilename
	}
	// 去除首尾点与空白，防止隐藏文件 / 纯点目录
	filename = strings.Trim(filename, ". ")
	if filename == "" {
		return "", ErrInvalidFilename
	}
	return filename, nil
}

// SanitizeExtension 从文件名提取并净化扩展名（小写字母数字，≤10 字符）；无扩展名返回空串。
func SanitizeExtension(filename string) string {
	ext := path.Ext(filename)
	ext = strings.TrimPrefix(ext, ".")
	ext = strings.ToLower(ext)
	if !extPattern.MatchString(ext) {
		return ""
	}
	return ext
}

// ObjectKeyExtension 返回由已校验 MIME 类型推导出的标准扩展名（含点）。
// Object Key 的后缀只能来自这里，绝不能使用用户文件名：否则 .php/.phtml
// 等主动内容后缀会被写进公网对象键。
func ObjectKeyExtension(mimeType string) string {
	if i := strings.IndexByte(mimeType, ';'); i >= 0 {
		mimeType = mimeType[:i]
	}
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/heic", "image/heif":
		return ".heic"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "video/quicktime":
		return ".mov"
	case "video/webm":
		return ".webm"
	default:
		return ""
	}
}

// ValidSlug 校验项目 slug 格式（小写字母数字与连字符）。
func ValidSlug(slug string) bool { return slugPattern.MatchString(slug) }

// GenerateObjectKey 生成安全 Object Key：
//
//	{project-slug}/{yyyy}/{mm}/{8位随机hex}.{ext}
//
// 禁止直接使用用户路径，防止文件覆盖、路径穿越、特殊字符与文件名冲突。
// GenerateObjectKey 生成安全 Object Key：
//
//	{project-slug}/{yyyy}/{mm}/{16位随机hex}{由 MIME 推导的扩展名}
//
// 文件名只用于安全校验，扩展名永远由 mimeType 决定，防止用户把 .php/.phtml
// 写进公网对象键。
func GenerateObjectKey(projectSlug string, filename, mimeType string) (string, error) {
	if !ValidSlug(projectSlug) {
		return "", errors.New("invalid project slug")
	}
	if _, err := SanitizeFilename(filename); err != nil {
		return "", err
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	now := time.Now()
	return fmt.Sprintf("%s/%d/%02d/%s%s", projectSlug, now.Year(), int(now.Month()), hex.EncodeToString(random), ObjectKeyExtension(mimeType)), nil
}

// GenerateObjectKeyFromUUID 使用项目 ID 短前缀生成 Object Key（项目 ID 不可用时兜底）。
func GenerateObjectKeyFromUUID(projectID uuid.UUID, filename, mimeType string) (string, error) {
	slug := strings.ReplaceAll(projectID.String(), "-", "")
	if len(slug) > 12 {
		slug = slug[:12]
	}
	return GenerateObjectKey(slug, filename, mimeType)
}
