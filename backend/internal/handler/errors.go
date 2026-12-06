package handler

import "github.com/rpicx-open/backend/internal/apierr"

// 错误码表搬到 internal/apierr：数值码既要在 handler 里用，也要在 middleware 的上传
// 配额闸门里用，而 handler 依赖 middleware，两处各自定义必然漂移（Spec 17-13）。
// 这里保留 handler.Code*/ErrorCode* 这些既有导出名（数百处调用方），只做别名。
const (
	CodeOK                   = apierr.CodeOK
	CodeInvalidRequest       = apierr.CodeInvalidRequest
	CodeUnauthorized         = apierr.CodeUnauthorized
	CodeForbidden            = apierr.CodeForbidden
	CodeNotFound             = apierr.CodeNotFound
	CodeConflict             = apierr.CodeConflict
	CodeRateLimited          = apierr.CodeRateLimited
	CodeInternal             = apierr.CodeInternal
	CodeStorageProbeFailed   = apierr.CodeStorageProbeFailed
	CodeServiceUnavailable   = apierr.CodeServiceUnavailable
	CodeAccountRestricted    = apierr.CodeAccountRestricted
	CodeFileTypeForbidden    = apierr.CodeFileTypeForbidden
	CodeStorageUnavailable   = apierr.CodeStorageUnavailable
	CodeStorageQuotaExceeded = apierr.CodeStorageQuotaExceeded
	CodeFileTooLarge         = apierr.CodeFileTooLarge
)

// 稳定错误码（Spec 09）：client 按 error_code 查本地翻译，不依赖后端 message 语言。
// 命名与前端 public/locales/*/errors.json 的 key 一一对应。
const (
	ErrorCodeInvalidRequest       = apierr.ErrorCodeInvalidRequest
	ErrorCodeUnauthorized         = apierr.ErrorCodeUnauthorized
	ErrorCodeForbidden            = apierr.ErrorCodeForbidden
	ErrorCodeNotFound             = apierr.ErrorCodeNotFound
	ErrorCodeConflict             = apierr.ErrorCodeConflict
	ErrorCodeRateLimited          = apierr.ErrorCodeRateLimited
	ErrorCodeInternal             = apierr.ErrorCodeInternal
	ErrorCodeStorageProbeFailed   = apierr.ErrorCodeStorageProbeFailed
	ErrorCodeServiceUnavailable   = apierr.ErrorCodeServiceUnavailable
	ErrorCodeAccountRestricted    = apierr.ErrorCodeAccountRestricted
	ErrorCodeFileTypeForbidden    = apierr.ErrorCodeFileTypeForbidden
	ErrorCodeStorageUnavailable   = apierr.ErrorCodeStorageUnavailable
	ErrorCodeStorageQuotaExceeded = apierr.ErrorCodeStorageQuotaExceeded
	ErrorCodeFileTooLarge         = apierr.ErrorCodeFileTooLarge
)

// errorCodeFor 把数值 code 映射为稳定错误码；未知 code 返回空串（前端回落到 message）。
func errorCodeFor(code int) string { return apierr.CodeString(code) }
