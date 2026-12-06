package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/apierr"
	"github.com/rpicx-open/backend/internal/model"
)

type QuotaReader interface {
	GetUser(context.Context, uuid.UUID) (*model.User, error)
}

// isAdminRole 与 rbac/audit 里的判定保持一致：只有这两个角色豁免配额闸门。
func isAdminRole(role string) bool { return role == "admin" || role == "super_admin" }

func userIDOrDash(r *http.Request) string {
	if userID, ok := UserID(r); ok {
		return userID.String()
	}
	return "-"
}

// QuotaGuard 上传闸门：登录、封禁、单文件大小与用户存储配额。
// 配额来自 users.storage_quota_bytes（注册时取系统默认值，管理员可单独调整）。
func QuotaGuard(reader QuotaReader, maxFileSize int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reject := func(status, code int, message string) {
				log.Printf("upload quota gate: reject user=%s path=%s status=%d error_code=%s", userIDOrDash(r), r.URL.Path, status, apierr.CodeString(code))
				apierr.WriteError(w, status, code, message)
			}
			userID, ok := UserID(r)
			if !ok {
				reject(http.StatusUnauthorized, apierr.CodeUnauthorized, "unauthorized")
				return
			}
			if reader == nil {
				reject(http.StatusServiceUnavailable, apierr.CodeServiceUnavailable, "quota unavailable")
				return
			}
			user, err := reader.GetUser(r.Context(), userID)
			if err != nil || user == nil {
				reject(http.StatusServiceUnavailable, apierr.CodeServiceUnavailable, "quota unavailable")
				return
			}
			if maxFileSize > 0 && r.ContentLength > maxFileSize {
				reject(http.StatusRequestEntityTooLarge, apierr.CodeFileTooLarge, "file too large")
				return
			}
			if user.BannedAt != nil {
				reject(http.StatusForbidden, apierr.CodeAccountRestricted, "account restricted")
				return
			}
			if isAdminRole(user.Role) {
				next.ServeHTTP(w, r)
				return
			}
			quota := user.StorageQuotaBytes
			if quota > 0 && user.StorageUsedBytes >= quota {
				apierr.WriteError(w, http.StatusRequestEntityTooLarge, apierr.CodeStorageQuotaExceeded, "storage quota exceeded, please contact the administrator")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var ErrQuotaExceeded = errors.New("storage quota exceeded")