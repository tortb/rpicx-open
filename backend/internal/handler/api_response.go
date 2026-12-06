package handler

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/rpicx-open/backend/internal/apierr"
)

type APIResponse struct {
	Code int `json:"code"`
	// ErrorCode 机器可读的稳定错误码（Spec 09）：前端据此查当前语言的文案，
	// 避免后端硬编码语言、前端二次翻译。成功响应为空。
	ErrorCode string      `json:"error_code,omitempty"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data,omitempty"`
}

func WriteAPIResponse(w http.ResponseWriter, status, code int, message string, data interface{}) {
	writeAPIResponse(w, status, code, "", message, data)
}

func WriteAPIError(w http.ResponseWriter, status, code int, message string) {
	writeAPIResponse(w, status, code, errorCodeFor(code), message, nil)
}

func writeAPIResponse(w http.ResponseWriter, status, code int, errorCode, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResponse{Code: code, ErrorCode: errorCode, Message: message, Data: data})
}
func writeAPIJSON(w http.ResponseWriter, status int, value interface{}) {
	WriteAPIResponse(w, status, CodeOK, "ok", value)
}
func writeAPIError(w http.ResponseWriter, status int, message string) {
	WriteAPIError(w, status, apierr.CodeForStatus(status), message)
}

// internalError 处理服务端内部错误：原始错误可能包含 DB 约束、驱动、存储路径或
// 网络拓扑等内部细节，只写服务端日志，对外统一返回通用文案（安全审查问题 18）。
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("internal error: %s %s: %v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// internalAPIError 同 internalError，只是使用 API 统一响应体格式。
func internalAPIError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("internal error: %s %s: %v", r.Method, r.URL.Path, err)
	WriteAPIError(w, http.StatusInternalServerError, CodeInternal, "internal error")
}
