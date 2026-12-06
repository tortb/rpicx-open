package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rpicx-open/backend/internal/apierr"
	"github.com/rpicx-open/backend/internal/upload"
)

// 上传被拒的每一种原因都要有自己稳定的 error_code（Spec 17-13）：
// 旧实现只写 http.Error 纯文本 + 状态码，前端一律兜底成「没有权限执行该操作」，
// 管理员/存量账号被配额闸门 403 时看不出到底是空间满还是权限问题。
func TestUploadRejectionReasonsHaveDistinctCodes(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "类型被禁", err: upload.ErrUnsupportedMedia, status: http.StatusUnsupportedMediaType, code: ErrorCodeFileTypeForbidden},
		{name: "单个文件超限", err: upload.ErrFileTooLarge, status: http.StatusRequestEntityTooLarge, code: ErrorCodeFileTooLarge},
		{name: "容量已满", err: upload.ErrQuotaExceeded, status: http.StatusRequestEntityTooLarge, code: ErrorCodeStorageQuotaExceeded},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code := uploadErrStatusAndCode(tc.err)
			if status != tc.status {
				t.Fatalf("status=%d want=%d", status, tc.status)
			}
			if apierr.CodeString(code) != tc.code {
				t.Fatalf("code=%d -> %q want %q", code, apierr.CodeString(code), tc.code)
			}
			seen[tc.code] = true
		})
	}
	// 同为 413 的两种原因不能共用一个错误码，否则「清理文件」和「换小文件」无从区分
	_, tooLarge := uploadErrStatusAndCode(upload.ErrFileTooLarge)
	_, quotaFull := uploadErrStatusAndCode(upload.ErrQuotaExceeded)
	if tooLarge == quotaFull {
		t.Fatalf("文件超限与容量已满必须映射到不同错误码，实际都是 %d", quotaFull)
	}
	if len(seen) != len(cases) {
		t.Fatalf("各拒绝原因必须映射到互不相同的错误码，实际=%v", seen)
	}
}

// 只写 {"error": ...} 的老信封也要带 error_code：TUS 分块与图片编辑直传都读这个壳，
// 缺码时前端只能按状态兜底。
func TestWriteErrorCarriesStableCode(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusForbidden, "nope")
	var payload struct {
		Error     string `json:"error"`
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Error != "nope" {
		t.Fatalf("老字段 error 必须保留: %+v", payload)
	}
	if payload.ErrorCode != ErrorCodeForbidden {
		t.Fatalf("error_code=%q want %q", payload.ErrorCode, ErrorCodeForbidden)
	}
}
