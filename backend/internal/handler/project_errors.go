package handler

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rpicx-open/backend/internal/project"
)

// mapProjectError 把项目平台的内部错误映射为用户可操作的中文提示。
// 已知业务错误返回明确指引；未知错误返回通用文案，避免向用户泄露内部细节。
func mapProjectError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case msg == project.ErrNoAccess.Error():
		return "无权执行该操作"
	case msg == project.ErrAPIKeyLimit.Error():
		return fmt.Sprintf("当前有效 API Key 已达上限（%d 个），请先撤销不再使用的 Key", project.MaxActiveAPIKeysPerProject)
	case msg == project.ErrAPIKeyExpired.Error():
		return "API Key 已过期，请重新签发"
	case msg == project.ErrAPIKeyRevoked.Error():
		return "API Key 已撤销"
	case msg == project.ErrProjectNotFound.Error():
		return "项目不存在或无权访问"
	case msg == project.ErrUploadSessionNotFound.Error():
		return "上传会话不存在或已过期，请重新发起上传"
	case errors.Is(err, project.ErrObjectNotApproved):
		return "对象不存在或尚未通过审核"
	case errors.Is(err, project.ErrInvalidFileType):
		return "文件内容与声明类型不符"
	case errors.Is(err, project.ErrUploadedSizeMismatch):
		return "上传文件大小与声明不符"
	case errors.Is(err, project.ErrInvalidContentType):
		return "文件类型（Content-Type）不合法"
	case errors.Is(err, project.ErrFileTooLarge):
		return "文件超过大小限制，请压缩后重试"
	case errors.Is(err, project.ErrQuotaExceeded):
		return "存储空间不足，请清理回收站或扩容后重试"
	case errors.Is(err, project.ErrFileTooSmall):
		return "文件大小必须大于 0"
	case strings.Contains(msg, "invalid object key"):
		return "对象 key 不合法，无法操作其他项目的对象"
	case strings.Contains(msg, "invalid prefix"):
		return "目录前缀不合法，无法浏览其他项目的对象"
	case strings.Contains(msg, "not allowed"):
		return "无权操作该资源"
	}
	return "操作失败，请稍后重试"
}
