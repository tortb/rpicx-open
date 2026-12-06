package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestErrorCodeForMapsKnownCodes(t *testing.T) {
	cases := map[int]string{
		CodeInvalidRequest:      ErrorCodeInvalidRequest,
		CodeUnauthorized:        ErrorCodeUnauthorized,
		CodeForbidden:           ErrorCodeForbidden,
		CodeNotFound:            ErrorCodeNotFound,
		CodeConflict:            ErrorCodeConflict,
		CodeRateLimited:         ErrorCodeRateLimited,
		CodeInternal:            ErrorCodeInternal,
		CodeStorageProbeFailed:  ErrorCodeStorageProbeFailed,
	}
	for code, want := range cases {
		if got := errorCodeFor(code); got != want {
			t.Errorf("errorCodeFor(%d)=%q want %q", code, got, want)
		}
	}
	if got := errorCodeFor(999999); got != "" {
		t.Errorf("unknown code should map to empty, got %q", got)
	}
}

// Spec 09：错误响应必须带稳定 error_code，前端据此本地化；成功响应不带。
func TestWriteAPIErrorExposesErrorCode(t *testing.T) {
	w := httptest.NewRecorder()
	WriteAPIError(w, 404, CodeNotFound, "user not found")
	var got APIResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ErrorCode != ErrorCodeNotFound {
		t.Fatalf("error_code=%q want %q", got.ErrorCode, ErrorCodeNotFound)
	}

	ok := httptest.NewRecorder()
	WriteAPIResponse(ok, 200, CodeOK, "ok", nil)
	var success APIResponse
	if err := json.Unmarshal(ok.Body.Bytes(), &success); err != nil {
		t.Fatal(err)
	}
	if success.ErrorCode != "" {
		t.Fatalf("success response should omit error_code, got %q", success.ErrorCode)
	}
}
