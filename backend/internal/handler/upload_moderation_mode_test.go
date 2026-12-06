package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/upload"
)

// jpegBytes 是能被 security.ValidateMediaFile 认下来的最小 JPEG 头。
func jpegBytes() []byte {
	return []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
}

func multipartUploadRequest(t *testing.T, filename string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="files"; filename="` + filename + `"`},
		"Content-Type":        {"image/jpeg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(jpegBytes()); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request.WithContext(context.WithValue(request.Context(), middleware.UserIDContextKey, uuid.New()))
}

func uploadResponseItems(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var payload struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, body)
	}
	if len(payload.Items) != 1 {
		t.Fatalf("items=%d want 1 body=%s", len(payload.Items), body)
	}
	return payload.Items
}

// 未配置审核提供方时（现网实测：moderation_configs 为空、没有 MODERATION_*/ONNX_* 环境变量），
// 上传响应必须说 manual，前端才不会把上传面板卡在「正在审核中」等一个永远不会来的结论。
func TestUploadReportsManualModerationMode(t *testing.T) {
	store := &linkUploadStore{}
	service, err := upload.NewService(store, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	h := NewUploadHandler(service, linkUploadEngine{}, "")
	h.SetModerationMode(func(context.Context, string) string { return ModerationModeManual })
	recorder := httptest.NewRecorder()
	h.Upload(recorder, multipartUploadRequest(t, "object.jpg"))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	items := uploadResponseItems(t, recorder.Body.Bytes())
	if items[0]["moderation_mode"] != ModerationModeManual {
		t.Fatalf("moderation_mode=%v want manual", items[0]["moderation_mode"])
	}
}

// 没注入判定（例如漏接线的调用方）必须退回 machine：保持改造前的「前端等审核结论」行为，
// 宁可多轮询一次，也不能因为漏注入把等待提示悄悄关掉。
func TestUploadDefaultsToMachineModerationMode(t *testing.T) {
	store := &linkUploadStore{}
	service, err := upload.NewService(store, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	h := NewUploadHandler(service, linkUploadEngine{}, "")
	recorder := httptest.NewRecorder()
	h.Upload(recorder, multipartUploadRequest(t, "object.jpg"))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	items := uploadResponseItems(t, recorder.Body.Bytes())
	if items[0]["moderation_mode"] != ModerationModeMachine {
		t.Fatalf("moderation_mode=%v want machine", items[0]["moderation_mode"])
	}
}

func TestModerationModeOfFallsBackToMachine(t *testing.T) {
	ctx := context.Background()
	if got := moderationModeOf(ctx, nil, "image"); got != ModerationModeMachine {
		t.Fatalf("nil func=%s want machine", got)
	}
	if got := moderationModeOf(ctx, func(context.Context, string) string { return "" }, "image"); got != ModerationModeMachine {
		t.Fatalf("empty=%s want machine", got)
	}
	manual := func(context.Context, string) string { return ModerationModeManual }
	if got := moderationModeOf(ctx, manual, "image"); got != ModerationModeManual {
		t.Fatalf("manual=%s", got)
	}
}

// 分片上传（大文件走的就是这条路）必须给出同样的字段，否则大文件仍会卡在「正在审核中」。
func TestTusMergeReportsModerationMode(t *testing.T) {
	userID := uuid.New()
	content := jpegBytes()
	for _, tc := range []struct {
		name string
		mode string
		want string
	}{
		{name: "未配置提供方", mode: ModerationModeManual, want: ModerationModeManual},
		{name: "已配置提供方", mode: ModerationModeMachine, want: ModerationModeMachine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tusState := upload.NewMemoryTusStore()
			tusService, err := upload.NewTusService(tusState, tusState)
			if err != nil {
				t.Fatal(err)
			}
			// storageConfigID 传 uuid.Nil：会话不带存储实体，合并时按默认存储落库
			session, err := tusService.Init(context.Background(), userID, "big-video.jpg", "image", "", "", int64(len(content)), 0, uuid.Nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := tusState.Append(context.Background(), session.ID, 0, bytes.NewReader(content)); err != nil {
				t.Fatal(err)
			}
			if err := tusState.UpdateOffset(context.Background(), session.ID, 0, int64(len(content))); err != nil {
				t.Fatal(err)
			}
			uploadStore := &linkUploadStore{}
			uploadService, err := upload.NewService(uploadStore, linkUploadEngine{}, upload.Config{MaxFileSize: 1024, StorageConfigID: uuid.New()})
			if err != nil {
				t.Fatal(err)
			}
			h := NewTusHandler(tusService, uploadService)
			h.SetModerationMode(func(context.Context, string) string { return tc.mode })
			request := httptest.NewRequest(http.MethodPost, "/api/v1/upload/tus/"+session.ID+"/merge", nil)
			request = request.WithContext(context.WithValue(request.Context(), middleware.UserIDContextKey, userID))
			recorder := httptest.NewRecorder()
			h.Merge(recorder, request)
			if recorder.Code != http.StatusCreated {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			var payload struct {
				Data struct {
					ModerationMode string `json:"moderation_mode"`
					Asset          struct {
						ID string `json:"id"`
					} `json:"asset"`
				} `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("unmarshal: %v body=%s", err, recorder.Body.String())
			}
			if payload.Data.ModerationMode != tc.want {
				t.Fatalf("moderation_mode=%q want %q", payload.Data.ModerationMode, tc.want)
			}
			if payload.Data.Asset.ID == "" {
				t.Fatalf("asset missing: %s", recorder.Body.String())
			}
		})
	}
}
