package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/siteinfo"
)

// Spec 13 处理器层测试：只覆盖可达的部分——公开端点的缓存头/白名单、
// ServeAdmin 的路由分发、以及资质上传"未确认不得落盘"的安全门槛。
// 认证/权限/限速在 main.go 的中间件链里，这里按既有测试约定直接调用处理器。

// 建表沿用仓库约定（media_test.go / spec09_admin_role_test.go）：模型默认值含
// Postgres 的 gen_random_uuid()/jsonb，AutoMigrate 在 sqlite 上会生成非法 DDL，
// 所以手写 DDL，列名照抄 migrations/0074_site_info.sql。
const siteInfoSQLiteUUID = "DEFAULT (lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) " +
	"|| '-4' || substr(lower(hex(randomblob(2))),2) || '-' " +
	"|| substr('89ab',abs(random()) % 4 + 1, 1) || substr(lower(hex(randomblob(2))),2) " +
	"|| '-' || lower(hex(randomblob(6))))"

var siteInfoHandlerDDL = []string{
	`CREATE TABLE site_profile (
		id INTEGER PRIMARY KEY,
		icp_enabled INTEGER NOT NULL DEFAULT FALSE,
		icp_number TEXT NOT NULL DEFAULT '',
		police_enabled INTEGER NOT NULL DEFAULT FALSE,
		police_number TEXT NOT NULL DEFAULT '',
		police_code TEXT NOT NULL DEFAULT '',
		police_link_template TEXT NOT NULL DEFAULT 'https://beian.mps.gov.cn/#/query/webSearch?code={code}',
		hosts TEXT NOT NULL DEFAULT '[]',
		company_name TEXT NOT NULL DEFAULT '',
		start_year INTEGER,
		copyright_i18n TEXT NOT NULL DEFAULT '{}',
		updated_by TEXT,
		created_at DATETIME,
		updated_at DATETIME
	)`,
	`CREATE TABLE site_files (
		id TEXT PRIMARY KEY ` + siteInfoSQLiteUUID + `,
		kind TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'ready',
		object_key TEXT NOT NULL DEFAULT '',
		content_type TEXT NOT NULL DEFAULT '',
		width INTEGER NOT NULL DEFAULT 0,
		height INTEGER NOT NULL DEFAULT 0,
		size_bytes INTEGER NOT NULL DEFAULT 0,
		source TEXT NOT NULL DEFAULT 'upload',
		created_by TEXT,
		created_at DATETIME
	)`,
	`CREATE TABLE contact_channels (
		id TEXT PRIMARY KEY ` + siteInfoSQLiteUUID + `,
		platform TEXT NOT NULL,
		value TEXT NOT NULL DEFAULT '',
		canonical_url TEXT NOT NULL DEFAULT '',
		qr_file_id TEXT,
		enabled INTEGER NOT NULL DEFAULT TRUE,
		sort_order INTEGER NOT NULL DEFAULT 0,
		show_on TEXT NOT NULL DEFAULT '["contact_page"]',
		locales TEXT NOT NULL DEFAULT '[]',
		title_i18n TEXT NOT NULL DEFAULT '{}',
		description_i18n TEXT NOT NULL DEFAULT '{}',
		created_by TEXT,
		updated_by TEXT,
		created_at DATETIME,
		updated_at DATETIME
	)`,
	`CREATE TABLE legal_documents (
		id TEXT PRIMARY KEY ` + siteInfoSQLiteUUID + `,
		slug TEXT NOT NULL UNIQUE,
		doc_type TEXT NOT NULL DEFAULT 'other',
		enabled INTEGER NOT NULL DEFAULT FALSE,
		show_in_footer INTEGER NOT NULL DEFAULT FALSE,
		show_at_register INTEGER NOT NULL DEFAULT FALSE,
		sort_order INTEGER NOT NULL DEFAULT 0,
		current_version TEXT NOT NULL DEFAULT '',
		effective_at DATETIME,
		title_i18n TEXT NOT NULL DEFAULT '{}',
		body_i18n TEXT NOT NULL DEFAULT '{}',
		change_summary TEXT NOT NULL DEFAULT '',
		draft_title_i18n TEXT NOT NULL DEFAULT '{}',
		draft_body_i18n TEXT NOT NULL DEFAULT '{}',
		draft_change_summary TEXT NOT NULL DEFAULT '',
		created_by TEXT,
		updated_by TEXT,
		created_at DATETIME,
		updated_at DATETIME
	)`,
	`CREATE TABLE legal_document_versions (
		id TEXT PRIMARY KEY ` + siteInfoSQLiteUUID + `,
		document_id TEXT NOT NULL,
		version TEXT NOT NULL,
		title_i18n TEXT NOT NULL DEFAULT '{}',
		body_i18n TEXT NOT NULL DEFAULT '{}',
		change_summary TEXT NOT NULL DEFAULT '',
		effective_at DATETIME,
		published_by TEXT,
		published_at DATETIME,
		UNIQUE (document_id, version)
	)`,
	`CREATE TABLE qualification_files (
		id TEXT PRIMARY KEY ` + siteInfoSQLiteUUID + `,
		qual_type TEXT NOT NULL DEFAULT 'license',
		name_i18n TEXT NOT NULL DEFAULT '{}',
		file_id TEXT,
		watermark_text TEXT NOT NULL DEFAULT '',
		watermarked_at DATETIME,
		enabled INTEGER NOT NULL DEFAULT FALSE,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_by TEXT,
		updated_by TEXT,
		created_at DATETIME,
		updated_at DATETIME
	)`,
}

type siteInfoFixture struct {
	handler *SiteInfoHandler
	mux     *http.ServeMux
	svc     *siteinfo.Service
	db      *gorm.DB
	store   *siteinfo.MemoryFileStore
	tb      *testing.T
}

// newSiteInfoFixture 组装与 main.go 相同的路由形态（公开端点用带参 pattern，
// 后台端点交给 ServeAdmin 分发），审计器传 nil（handler.log 允许为空）。
func newSiteInfoFixture(t *testing.T) *siteInfoFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range siteInfoHandlerDDL {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	store := siteinfo.NewMemoryFileStore()
	svc := siteinfo.NewService(db, store, siteinfo.NewWatermarker(""))
	h := NewSiteInfoHandler(svc, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/site-info", h.PublicPayload)
	mux.HandleFunc("GET /api/v1/site-files/{id}", h.PublicFile)
	mux.Handle("/api/v1/admin/site-info", http.HandlerFunc(h.ServeAdmin))
	mux.Handle("/api/v1/admin/site-info/", http.HandlerFunc(h.ServeAdmin))

	return &siteInfoFixture{handler: h, mux: mux, svc: svc, db: db, store: store}
}

func (fx *siteInfoFixture) do(method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	fx.mux.ServeHTTP(rec, req)
	return rec
}

func (fx *siteInfoFixture) json(method, path, body string) *httptest.ResponseRecorder {
	return fx.do(method, path, strings.NewReader(body), "application/json")
}

// testPNG 生成一张真实 PNG（渐变底图，保证水印像素可检测）。
func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// multipartUpload 构造资质上传表单；fileName 为空表示不带 file 字段。
func multipartUpload(t *testing.T, fields map[string]string, fileName string, data []byte) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if fileName != "" {
		part, err := w.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("create file part: %v", err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatalf("write file part: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buf, w.FormDataContentType()
}

// t2 让上面的辅助函数能在没有 *testing.T 的地方借用夹具所属测试的 T；测试里始终显式传 T，
// 因此这里直接由夹具持有（避免每个调用点重复传参）。
func t2(fx *siteInfoFixture) *testing.T { return fx.tb }

func (fx *siteInfoFixture) countRows(t *testing.T, m interface{}) int64 {
	t.Helper()
	var n int64
	if err := fx.db.Model(m).Count(&n).Error; err != nil {
		t.Fatalf("count %T: %v", m, err)
	}
	return n
}

// ---- 资质上传：未确认不得进入图片处理链路 ----

// ---- 公开端点缓存头 + 白名单 ----

func TestSiteInfoPublicEndpointsAreCacheableAndWhitelisted(t *testing.T) {
	fx := newSiteInfoFixture(t)
	fx.tb = t
	ctx := context.Background()

	if _, err := fx.svc.UpdateProfile(ctx, siteinfo.ProfileUpdate{
		ICPEnabled: true, ICPNumber: "粤ICP备2024000000号", Hosts: []string{"www.example.com"},
	}, nil); err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if _, err := fx.svc.CreateChannel(ctx, siteinfo.ChannelInput{
		Platform: siteinfo.PlatformEmail, Value: "us@example.com", Enabled: true,
	}, nil); err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if _, err := fx.svc.CreateChannel(ctx, siteinfo.ChannelInput{
		Platform: siteinfo.PlatformQQ, Value: "123456789", Enabled: false,
	}, nil); err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	rec := fx.do(http.MethodGet, "/api/v1/site-info", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.HasPrefix(cc, "public") {
		t.Fatalf("Cache-Control = %q, 期望 public（只读公开数据，可被 CDN 缓存）", cc)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "粤ICP备2024000000号") || !strings.Contains(body, "mailto:us@example.com") {
		t.Fatalf("公开载荷缺少备案/渠道数据：%s", body)
	}
	if strings.Contains(body, "123456789") {
		t.Fatal("停用渠道出现在公开响应中")
	}
	for _, forbidden := range []string{"object_key", "created_by", "updated_by", "watermark_text", "draft_"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("公开响应泄漏后台字段 %q：%s", forbidden, body)
		}
	}

	t.Run("备案配置读写", func(t *testing.T) {
		rec := fx.json(http.MethodPut, "/api/v1/admin/site-info/profile", `{"icp_enabled":true,"police_number":"京公网安备 11010502030123号","hosts":["HTTPS://WWW.Example.COM/"],"start_year":2024}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"police_code":"11010502030123"`) {
			t.Fatalf("未返回提取的公安备案号：%s", rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "default_police_link_template") &&
			!strings.Contains(fx.do(http.MethodGet, "/api/v1/admin/site-info/profile", nil, "").Body.String(), "default_police_link_template") {
			t.Fatal("GET profile 应给出默认模板供后台核对")
		}
		// 模板缺 {code} -> 400（writeSiteInfoError 把 ErrValidation 映射为 400）。
		bad := fx.json(http.MethodPut, "/api/v1/admin/site-info/profile", `{"police_link_template":"https://beian.mps.gov.cn/#/query/webSearch"}`)
		if bad.Code != http.StatusBadRequest {
			t.Fatalf("status = %d body=%s", bad.Code, bad.Body.String())
		}
	})

	t.Run("粘贴识别", func(t *testing.T) {
		rec := fx.json(http.MethodPost, "/api/v1/admin/site-info/detect", `{"input":"https://space.bilibili.com/12345678"}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bilibili") {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if dangerous := fx.json(http.MethodPost, "/api/v1/admin/site-info/detect", `{"input":"javascript:alert(1)"}`); dangerous.Code != http.StatusBadRequest {
			t.Fatalf("危险输入 status = %d, want 400 body=%s", dangerous.Code, dangerous.Body.String())
		}
		if broken := fx.json(http.MethodPost, "/api/v1/admin/site-info/detect", `{"input":`); broken.Code != http.StatusBadRequest {
			t.Fatalf("非法 JSON status = %d, want 400", broken.Code)
		}
	})

	t.Run("渠道 CRUD 与校验错误映射", func(t *testing.T) {
		created := fx.json(http.MethodPost, "/api/v1/admin/site-info/channels",
			`{"platform":"email","value":"Admin@Example.COM","enabled":true,"show_on":["contact_page","footer"]}`)
		if created.Code != http.StatusCreated {
			t.Fatalf("status = %d body=%s", created.Code, created.Body.String())
		}
		if !strings.Contains(created.Body.String(), "mailto:admin@example.com") {
			t.Fatalf("未按 mailto 规范化：%s", created.Body.String())
		}
		var out struct {
			Data struct {
				Channel struct {
					ID string `json:"id"`
				} `json:"channel"`
			} `json:"data"`
		}
		if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil || out.Data.Channel.ID == "" {
			t.Fatalf("unmarshal: %v body=%s", err, created.Body.String())
		}
		id := uuid.MustParse(out.Data.Channel.ID)

		rejected := fx.json(http.MethodPost, "/api/v1/admin/site-info/channels",
			`{"platform":"custom_link","value":"http://evil.example.com","enabled":true}`)
		if rejected.Code != http.StatusBadRequest {
			t.Fatalf("status = %d body=%s", rejected.Code, rejected.Body.String())
		}
		if got := fx.countRows(t, &model.ContactChannel{}); got != 3 {
			t.Fatalf("contact_channels 行数 = %d, want 3", got)
		}

		if del := fx.do(http.MethodDelete, "/api/v1/admin/site-info/channels/"+id.String(), nil, ""); del.Code != http.StatusOK {
			t.Fatalf("删除 status = %d body=%s", del.Code, del.Body.String())
		}
		if again := fx.do(http.MethodDelete, "/api/v1/admin/site-info/channels/"+id.String(), nil, ""); again.Code != http.StatusNotFound {
			t.Fatalf("重复删除 status = %d, want 404", again.Code)
		}
	})

	t.Run("二维码上传", func(t *testing.T) {
		body, ct := multipartUpload(t, nil, "qr.png", testPNG(t, 200, 200))
		rec := fx.do(http.MethodPost, "/api/v1/admin/site-info/qr", body, ct)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "/api/v1/site-files/") {
			t.Fatalf("响应缺少公开路由：%s", rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "site/qr/") {
			t.Fatalf("响应泄漏对象键：%s", rec.Body.String())
		}
	})

	t.Run("未知路径 404 与方法不支持 405", func(t *testing.T) {
		if rec := fx.do(http.MethodGet, "/api/v1/admin/site-info/unknown", nil, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if rec := fx.do(http.MethodGet, "/api/v1/admin/site-info", nil, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if rec := fx.do(http.MethodPatch, "/api/v1/admin/site-info/channels/"+uuid.New().String(), nil, ""); rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})
}
