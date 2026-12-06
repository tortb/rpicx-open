// Package apierr 定义跨层复用的稳定错误码与统一错误响应体（Spec 09）。
//
// 单独成包的原因：错误码既被 handler 用于业务响应，也被 middleware 的上传配额闸门
// （QuotaGuard）用于拒绝响应，而 handler 依赖 middleware，两者互为导入方会成环。
// 这里只放「码表 + 写法」，不含任何业务判断。
//
// 命名约定：error_code 是小写下划线串，前端 public/locales/<lang>/errors.json 里
// 有同名 key；新增码必须同时补四语文案，否则前端会退化成 HTTP 状态兜底文案。
package apierr

import (
	"encoding/json"
	"net/http"
)

// 数值码：HTTP 状态 × 100 + 序号，便于人眼定位来源。
const (
	CodeOK                   = 0
	CodeInvalidRequest       = 40001
	CodeUnauthorized         = 40101
	CodeForbidden            = 40301
	CodeNotFound             = 40401
	CodeConflict             = 40901
	CodeRateLimited          = 42901
	CodeInternal             = 50001
	CodeStorageProbeFailed   = 50201
	CodeServiceUnavailable   = 50301
	CodeAccountRestricted    = 40306
	CodeFileTypeForbidden    = 40307
	CodeStorageUnavailable   = 40902
	CodeStorageQuotaExceeded = 41301
	CodeFileTooLarge         = 41302
)

// 稳定错误码（Spec 09）：client 按 error_code 查本地翻译，不依赖后端 message 语言。
// 命名与前端 public/locales/*/errors.json 的 key 一一对应。
const (
	ErrorCodeInvalidRequest       = "invalid_request"
	ErrorCodeUnauthorized         = "unauthorized"
	ErrorCodeForbidden            = "forbidden"
	ErrorCodeNotFound             = "not_found"
	ErrorCodeConflict             = "conflict"
	ErrorCodeRateLimited          = "rate_limited"
	ErrorCodeInternal             = "internal"
	ErrorCodeStorageProbeFailed   = "storage_probe_failed"
	ErrorCodeServiceUnavailable   = "service_unavailable"
	ErrorCodeAccountRestricted    = "account_restricted"
	ErrorCodeFileTypeForbidden    = "file_type_forbidden"
	ErrorCodeStorageUnavailable   = "storage_unavailable"
	ErrorCodeStorageQuotaExceeded = "storage_quota_exceeded"
	ErrorCodeFileTooLarge         = "file_too_large"
)

// Response 统一响应信封。handler.APIResponse 与闸门直写的外壳字段完全一致，
// 前端只需认一份结构（message/error 都读，error_code 优先本地化）。
type Response struct {
	Code int `json:"code"`
	// ErrorCode 机器可读的稳定错误码（Spec 09）：前端据此查当前语言的文案。
	ErrorCode string      `json:"error_code,omitempty"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
}

// codeStrings 数值码 → 稳定错误码。未知码返回空串（前端回落到 message）。
var codeStrings = map[int]string{
	CodeInvalidRequest:       ErrorCodeInvalidRequest,
	CodeUnauthorized:         ErrorCodeUnauthorized,
	CodeForbidden:            ErrorCodeForbidden,
	CodeNotFound:             ErrorCodeNotFound,
	CodeConflict:             ErrorCodeConflict,
	CodeRateLimited:          ErrorCodeRateLimited,
	CodeInternal:             ErrorCodeInternal,
	CodeStorageProbeFailed:   ErrorCodeStorageProbeFailed,
	CodeServiceUnavailable:   ErrorCodeServiceUnavailable,
	CodeAccountRestricted:    ErrorCodeAccountRestricted,
	CodeFileTypeForbidden:    ErrorCodeFileTypeForbidden,
	CodeStorageUnavailable:   ErrorCodeStorageUnavailable,
	CodeStorageQuotaExceeded: ErrorCodeStorageQuotaExceeded,
	CodeFileTooLarge:         ErrorCodeFileTooLarge,
}

// CodeString 返回数值码对应的稳定错误码；未知码返回空串。
func CodeString(code int) string { return codeStrings[code] }

// CodeForStatus 按 HTTP 状态推一个兜底数值码：用于历史上只写状态码、没有细分原因的路径
// （writeError 一族），让前端至少能按码取文案而不是按状态取通用文案。
func CodeForStatus(status int) int {
	switch status {
	case http.StatusBadRequest:
		return CodeInvalidRequest
	case http.StatusUnauthorized:
		return CodeUnauthorized
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusConflict:
		return CodeConflict
	case http.StatusMethodNotAllowed:
		return CodeInvalidRequest
	case http.StatusRequestEntityTooLarge:
		return CodeFileTooLarge
	case http.StatusUnsupportedMediaType:
		return CodeFileTypeForbidden
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusServiceUnavailable:
		return CodeServiceUnavailable
	default:
		return CodeInternal
	}
}

// WriteError 写出带稳定错误码的统一信封（错误响应专用）。
func WriteError(w http.ResponseWriter, status, code int, message string) {
	WriteResponse(w, status, code, CodeString(code), message, nil)
}

// WriteResponse 写统一信封；errorCode 为空时不落 error_code 字段（成功响应）。
func WriteResponse(w http.ResponseWriter, status, code int, errorCode, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Response{Code: code, ErrorCode: errorCode, Message: message, Data: data})
}
