package siteinfo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/rpicx-open/backend/internal/model"
)

// ---- 测试夹具 ----
//
// 建表沿用本仓库既有约定（见 handler/media_test.go、spec09_admin_role_test.go）：
// 模型默认值含 Postgres 的 gen_random_uuid()/jsonb，AutoMigrate 在 sqlite 上会生成非法 DDL，
// 因此手写 CREATE TABLE。列名严格照抄 migrations/0074_site_info.sql（snake_case、*_i18n），
// 类型换成 sqlite 接受的 TEXT/INTEGER/DATETIME——这样测试同时锁住
// "gorm 推导出的列名 == 线上迁移的列名"：字段改名会在这里失败，而不是上线后 500。

// sqliteUUIDDefault 用 randomblob 拼出 uuid4 形态的字符串默认值，对应线上的
// `DEFAULT gen_random_uuid()`；配合 gorm 的 RETURNING，service 创建的记录能拿到真实主键。
const sqliteUUIDDefault = "DEFAULT (lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) " +
	"|| '-4' || substr(lower(hex(randomblob(2))),2) || '-' " +
	"|| substr('89ab',abs(random()) % 4 + 1, 1) || substr(lower(hex(randomblob(2))),2) " +
	"|| '-' || lower(hex(randomblob(6))))"

var siteInfoDDL = []string{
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
		id TEXT PRIMARY KEY ` + sqliteUUIDDefault + `,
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
		id TEXT PRIMARY KEY ` + sqliteUUIDDefault + `,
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
		id TEXT PRIMARY KEY ` + sqliteUUIDDefault + `,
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
		id TEXT PRIMARY KEY ` + sqliteUUIDDefault + `,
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
		id TEXT PRIMARY KEY ` + sqliteUUIDDefault + `,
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

// recordingFileStore 是 FileStore 的内存实现，额外记录调用次数与写入字节，
// 用于断言"只写了加水印的那一份、原图从未落盘"。
type recordingFileStore struct {
	mu      sync.RWMutex
	objects map[string][]byte
	types   map[string]string
	puts    int
	deletes int
}

func newRecordingFileStore() *recordingFileStore {
	return &recordingFileStore{objects: map[string][]byte{}, types: map[string]string{}}
}

func (s *recordingFileStore) Put(_ context.Context, key string, data []byte, contentType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	s.objects[key] = cp
	s.types[key] = contentType
	s.puts++
	return nil
}

func (s *recordingFileStore) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, ok := s.objects[key]
	if !ok {
		return nil, ErrNotFound
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, nil
}

func (s *recordingFileStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	delete(s.types, key)
	s.deletes++
	return nil
}

func (s *recordingFileStore) count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.objects)
}

func (s *recordingFileStore) putCalls() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.puts
}

func (s *recordingFileStore) keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.objects))
	for k := range s.objects {
		out = append(out, k)
	}
	return out
}

// holds 判断是否有某个存储对象与给定字节完全一致（用来证明原图未落盘）。
func (s *recordingFileStore) holds(data []byte) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.objects {
		if bytes.Equal(v, data) {
			return true
		}
	}
	return false
}

type serviceFixture struct {
	svc   *Service
	db    *gorm.DB
	store *recordingFileStore
	actor uuid.UUID
	ctx   context.Context
}

func newServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()
	// 关闭 gorm 日志：本测试大量走"预期内的 record not found"分支，噪音会淹没真实失败。
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	for _, ddl := range siteInfoDDL {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}
	store := newRecordingFileStore()
	actor := uuid.New()
	return &serviceFixture{
		svc:   NewService(db, store, NewWatermarker("")),
		db:    db,
		store: store,
		actor: actor,
		ctx:   context.Background(),
	}
}

func (f *serviceFixture) actorPtr() *uuid.UUID { return &f.actor }

func (f *serviceFixture) channel(t *testing.T, in ChannelInput) *model.ContactChannel {
	t.Helper()
	ch, err := f.svc.CreateChannel(f.ctx, in, f.actorPtr())
	if err != nil {
		t.Fatalf("CreateChannel(%+v): %v", in, err)
	}
	return ch
}

func (f *serviceFixture) reloadChannel(t *testing.T, id uuid.UUID) model.ContactChannel {
	t.Helper()
	var ch model.ContactChannel
	if err := f.db.First(&ch, "id = ?", id).Error; err != nil {
		t.Fatalf("reload channel %s: %v", id, err)
	}
	return ch
}

func (f *serviceFixture) reloadProfile(t *testing.T) model.SiteProfile {
	t.Helper()
	var p model.SiteProfile
	if err := f.db.First(&p, "id = ?", 1).Error; err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	return p
}

func (f *serviceFixture) siteFile(t *testing.T, id uuid.UUID) model.SiteFile {
	t.Helper()
	var file model.SiteFile
	if err := f.db.First(&file, "id = ?", id).Error; err != nil {
		t.Fatalf("reload site file %s: %v", id, err)
	}
	return file
}

func (f *serviceFixture) payload(t *testing.T) *PublicPayload {
	t.Helper()
	p, err := f.svc.PublicPayload(f.ctx)
	if err != nil {
		t.Fatalf("PublicPayload: %v", err)
	}
	return p
}

func (f *serviceFixture) countRows(t *testing.T, m interface{}) int64 {
	t.Helper()
	var n int64
	if err := f.db.Model(m).Count(&n).Error; err != nil {
		t.Fatalf("count %T: %v", m, err)
	}
	return n
}

func (f *serviceFixture) dataOf(t *testing.T, key string) []byte {
	t.Helper()
	data, err := f.store.Get(f.ctx, key)
	if err != nil {
		t.Fatalf("get %q: %v", key, err)
	}
	return data
}

// uploadQualification 用真实 PNG 走"上传 -> 水印 -> pending"链路。

func marshal(t *testing.T, v interface{}) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}

func mustQRPNG(t *testing.T) []byte {
	t.Helper()
	return mustEncodePNG(t, gradientRGBA(200, 200))
}

// ---- 1. 渠道创建/更新的校验与落库 ----

func TestChannelPersistenceAndValidation(t *testing.T) {
	f := newServiceFixture(t)

	t.Run("有效邮箱渠道按规范化 mailto 落库", func(t *testing.T) {
		created := f.channel(t, ChannelInput{
			Platform: PlatformEmail, Value: "Owner@Example.COM", Enabled: true,
			ShowOn: []string{ShowOnFooter, ShowOnErrorPages, "bogus"},
		})
		if created.ID == uuid.Nil {
			t.Fatal("创建后未拿到主键")
		}
		stored := f.reloadChannel(t, created.ID)
		if stored.Value != "owner@example.com" {
			t.Fatalf("value = %q，期望小写规范化", stored.Value)
		}
		if stored.CanonicalURL != "mailto:owner@example.com" {
			t.Fatalf("canonical_url = %q, want mailto:owner@example.com", stored.CanonicalURL)
		}
		if got := string(stored.ShowOn); !strings.Contains(got, ShowOnFooter) || strings.Contains(got, "bogus") {
			t.Fatalf("show_on = %s，应过滤未知位置并保留合法值", got)
		}
		if stored.CreatedBy == nil || stored.UpdatedBy == nil || *stored.CreatedBy != f.actor {
			t.Fatal("created_by/updated_by 应记录操作人（后台字段，公开载荷不得外泄）")
		}
		// 新渠道追加到末尾：sort_order 递增。
		second := f.channel(t, ChannelInput{Platform: PlatformQQ, Value: "123456789", Enabled: true})
		if got := f.reloadChannel(t, second.ID); got.SortOrder <= stored.SortOrder {
			t.Fatalf("sort_order = %d，应大于前一条的 %d", got.SortOrder, stored.SortOrder)
		}
	})

	t.Run("更新渠道改写落库字段", func(t *testing.T) {
		ch := f.channel(t, ChannelInput{Platform: PlatformTelegram, Value: "@old_channel", Enabled: true})
		updated, err := f.svc.UpdateChannel(f.ctx, ch.ID, ChannelInput{
			Platform: PlatformTelegram, Value: "t.me/new_channel", Enabled: false,
		}, f.actorPtr())
		if err != nil {
			t.Fatalf("UpdateChannel: %v", err)
		}
		if updated.CanonicalURL != "https://t.me/new_channel" {
			t.Fatalf("canonical_url = %q", updated.CanonicalURL)
		}
		stored := f.reloadChannel(t, ch.ID)
		if stored.Enabled {
			t.Fatal("enabled 未更新为 false")
		}
		if stored.CanonicalURL != "https://t.me/new_channel" {
			t.Fatalf("落库 canonical_url = %q", stored.CanonicalURL)
		}
	})

	t.Run("保存时拒绝危险或不匹配的输入", func(t *testing.T) {
		cases := []struct {
			name    string
			in      ChannelInput
			wantErr error
		}{
			{
				name:    "http 自定义链接",
				in:      ChannelInput{Platform: PlatformCustomLink, Value: "http://example.com/contact"},
				wantErr: ErrInvalidScheme,
			},
			{
				name:    "canonical_url 为 http",
				in:      ChannelInput{Platform: PlatformCustomLink, Value: "https://good.example.com", CanonicalURL: "http://bad.example.com"},
				wantErr: ErrInvalidScheme,
			},
			{
				name:    "javascript 协议",
				in:      ChannelInput{Platform: PlatformCustomLink, Value: "javascript:alert(1)"},
				wantErr: ErrInvalidValue,
			},
			{
				name:    "javascript 带宿主仍非 https",
				in:      ChannelInput{Platform: PlatformCustomLink, Value: "javascript://evil.com/%0aalert(1)"},
				wantErr: ErrInvalidScheme,
			},
			{
				name:    "data 协议带宿主",
				in:      ChannelInput{Platform: PlatformCustomLink, Value: "data://evil.com/text/html"},
				wantErr: ErrInvalidScheme,
			},
			{
				name:    "邮箱字段塞 javascript",
				in:      ChannelInput{Platform: PlatformEmail, Value: "javascript:alert(1)"},
				wantErr: ErrInvalidValue,
			},
			{
				name:    "telegram 平台配 x.com 宿主",
				in:      ChannelInput{Platform: PlatformTelegram, Value: "https://x.com/someone"},
				wantErr: ErrInvalidValue,
			},
			{
				name:    "x 平台配 t.me 宿主",
				in:      ChannelInput{Platform: PlatformX, Value: "https://t.me/someone"},
				wantErr: ErrInvalidValue,
			},
			{
				name:    "youtube 平台配非平台宿主",
				in:      ChannelInput{Platform: PlatformYouTube, Value: "https://vimeo.com/someone"},
				wantErr: ErrUnsupportedHost,
			},
			{
				name:    "未知平台",
				in:      ChannelInput{Platform: "myspace", Value: "https://example.com"},
				wantErr: ErrUnknownPlatform,
			},
			{
				name:    "非二维码平台空值",
				in:      ChannelInput{Platform: PlatformEmail, Value: "   "},
				wantErr: ErrEmptyValue,
			},
		}
		before := f.countRows(t, &model.ContactChannel{})
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := f.svc.CreateChannel(f.ctx, tc.in, f.actorPtr())
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("CreateChannel err = %v, want errors.Is(%v)", err, tc.wantErr)
				}
				if after := f.countRows(t, &model.ContactChannel{}); after != before {
					t.Fatalf("非法输入仍写入渠道行：%d -> %d", before, after)
				}
			})
		}
	})

	t.Run("更新被拒时保留原值", func(t *testing.T) {
		ch := f.channel(t, ChannelInput{Platform: PlatformCustomLink, Value: "https://good.example.com", Enabled: true})
		_, err := f.svc.UpdateChannel(f.ctx, ch.ID, ChannelInput{
			Platform: PlatformCustomLink, Value: "http://evil.example.com", Enabled: true,
		}, f.actorPtr())
		if !errors.Is(err, ErrInvalidScheme) {
			t.Fatalf("err = %v, want ErrInvalidScheme", err)
		}
		if got := f.reloadChannel(t, ch.ID); got.CanonicalURL != "https://good.example.com" {
			t.Fatalf("非法更新覆盖了原值: %q", got.CanonicalURL)
		}
		if _, err := f.svc.UpdateChannel(f.ctx, uuid.New(), ChannelInput{
			Platform: PlatformEmail, Value: "a@example.com",
		}, f.actorPtr()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("更新不存在渠道 err = %v, want ErrNotFound", err)
		}
	})

	t.Run("二维码引用校验", func(t *testing.T) {
		missing := uuid.New()
		if _, err := f.svc.CreateChannel(f.ctx, ChannelInput{
			Platform: PlatformQROnly, QRFileID: &missing, Enabled: true,
		}, f.actorPtr()); !errors.Is(err, ErrValidation) {
			t.Fatalf("引用不存在二维码 err = %v, want ErrValidation(qr_file_not_found)", err)
		}
		file, err := f.svc.CreateQRFile(f.ctx, mustQRPNG(t), f.actorPtr())
		if err != nil {
			t.Fatalf("CreateQRFile: %v", err)
		}
		notQR := uuid.New()
		if err := f.db.Exec("INSERT INTO site_files (id, kind, status, object_key) VALUES (?, 'qualification', 'ready', 'site/qualification/x.png')", notQR).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		if _, err := f.svc.CreateChannel(f.ctx, ChannelInput{
			Platform: PlatformQROnly, QRFileID: &notQR, Enabled: true,
		}, f.actorPtr()); !errors.Is(err, ErrValidation) {
			t.Fatalf("引用非二维码文件 err = %v, want ErrValidation(qr_file_wrong_kind)", err)
		}
		ch := f.channel(t, ChannelInput{Platform: PlatformQROnly, QRFileID: &file.ID, Enabled: true})
		if got := f.reloadChannel(t, ch.ID); got.QRFileID == nil || *got.QRFileID != file.ID {
			t.Fatalf("qr_file_id = %v", got.QRFileID)
		}
		if err := f.svc.DeleteChannel(f.ctx, ch.ID); err != nil {
			t.Fatalf("DeleteChannel: %v", err)
		}
		if err := f.svc.DeleteChannel(f.ctx, ch.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("重复删除 err = %v, want ErrNotFound", err)
		}
	})

	t.Run("重排后按 sort_order 读取", func(t *testing.T) {
		// 独立夹具：ReorderChannels 按给定顺序写入 0..n-1，与既有渠道的 sort_order 会并列，
		// 并列时按 created_at 兜底，因此这里只用两条新渠道验证重排生效。
		g := newServiceFixture(t)
		a := g.channel(t, ChannelInput{Platform: PlatformEmail, Value: "order-a@example.com", Enabled: true})
		b := g.channel(t, ChannelInput{Platform: PlatformEmail, Value: "order-b@example.com", Enabled: true})

		assertFirst := func(want uuid.UUID) {
			t.Helper()
			items, err := g.svc.ListChannels(g.ctx)
			if err != nil {
				t.Fatalf("ListChannels: %v", err)
			}
			if len(items) != 2 || items[0].ID != want {
				t.Fatalf("首位应为 %s，实际 %+v", want, items)
			}
		}
		assertFirst(a.ID)
		if err := g.svc.ReorderChannels(g.ctx, []uuid.UUID{b.ID, a.ID}); err != nil {
			t.Fatalf("ReorderChannels: %v", err)
		}
		assertFirst(b.ID)
		// 重排会主动失效缓存：公开载荷顺序跟随后台设置。
		if got := g.payload(t).Channels; len(got) != 2 || got[0].ID != b.ID.String() {
			t.Fatalf("公开载荷渠道顺序 = %+v", got)
		}
	})
}

// ---- 2. 公开载荷是只读白名单 ----

// ---- 3. 公开载荷缓存与主动失效 ----

func TestPublicPayloadCacheIsInvalidatedOnDemand(t *testing.T) {
	f := newServiceFixture(t)

	first := f.payload(t)
	if len(first.Channels) != 0 {
		t.Fatalf("初始渠道数 = %d", len(first.Channels))
	}

	f.channel(t, ChannelInput{Platform: PlatformEmail, Value: "a@example.com", Enabled: true})
	second := f.payload(t)
	if len(second.Channels) != 1 {
		t.Fatalf("后台写入后应即时失效，channels = %d", len(second.Channels))
	}

	// 绕过 service 直接写库：下一次读取必须仍命中缓存（证明确实缓存过，而不是每次都查库）。
	if err := f.db.Create(&model.ContactChannel{
		ID: uuid.New(), Platform: PlatformEmail, Value: "b@example.com",
		CanonicalURL: "mailto:b@example.com", Enabled: true,
		ShowOn: datatypes.JSON([]byte(`["contact_page"]`)),
	}).Error; err != nil {
		t.Fatalf("direct insert: %v", err)
	}
	cached := f.payload(t)
	if len(cached.Channels) != 1 {
		t.Fatalf("未失效时应命中缓存，channels = %d, want 1", len(cached.Channels))
	}
	if elapsed := time.Since(f.svc.cachedAt); elapsed >= f.svc.ttl {
		t.Fatalf("夹具前提被破坏：缓存已过期 (%v)", elapsed)
	}

	f.svc.Invalidate()
	fresh := f.payload(t)
	if len(fresh.Channels) != 2 {
		t.Fatalf("Invalidate 后应重建载荷，channels = %d, want 2", len(fresh.Channels))
	}
	if marshal(t, f.payload(t)) != marshal(t, fresh) {
		t.Fatal("重建后连续两次读取的公开载荷不一致")
	}
}

// 拦截页申诉入口靠 OnInvalidate 监听器同步刷新（main 里的接线），所以监听器必须
// 每次失效都被调到，且单个监听器 panic 不能带走其余监听器或缓存失效本身。
func TestOnInvalidateListeners(t *testing.T) {
	f := newServiceFixture(t)

	var first, third int
	f.svc.OnInvalidate(func() { first++ })
	f.svc.OnInvalidate(func() { panic("监听器故障") })
	f.svc.OnInvalidate(func() { third++ })

	f.svc.Invalidate()
	f.svc.Invalidate()
	if first != 2 || third != 2 {
		t.Fatalf("监听器调用次数 first=%d third=%d，期望各 2 次", first, third)
	}

	// 缓存确实被清掉了：直接写库后读取应看到新数据。
	if err := f.db.Create(&model.ContactChannel{
		ID: uuid.New(), Platform: PlatformEmail, Value: "c@example.com",
		CanonicalURL: "mailto:c@example.com", Enabled: true,
		ShowOn: datatypes.JSON([]byte(`["error_pages"]`)),
	}).Error; err != nil {
		t.Fatalf("direct insert: %v", err)
	}
	f.svc.Invalidate()
	if got := f.payload(t); len(got.Channels) != 1 || got.Channels[0].ShowOn[0] != ShowOnErrorPages {
		t.Fatalf("Invalidate 后载荷未更新：%+v", got.Channels)
	}

	f.svc.OnInvalidate(nil) // nil 应被忽略而不是注册进去
	f.svc.Invalidate()
}

// ---- 4. 备案/版权更新 ----

func TestUpdateProfile(t *testing.T) {
	f := newServiceFixture(t)

	t.Run("懒创建单例行", func(t *testing.T) {
		p, err := f.svc.Profile(f.ctx)
		if err != nil {
			t.Fatalf("Profile: %v", err)
		}
		if p.ID != 1 || p.PoliceLinkTemplate != DefaultPoliceLinkTemplate {
			t.Fatalf("profile = %+v", p)
		}
		if got := f.countRows(t, &model.SiteProfile{}); got != 1 {
			t.Fatalf("site_profile 行数 = %d, want 1", got)
		}
		if again, err := f.svc.Profile(f.ctx); err != nil || again.ID != 1 {
			t.Fatalf("重复读取应复用同一行：%+v %v", again, err)
		}
	})

	t.Run("模板缺少 {code} 被拒绝", func(t *testing.T) {
		_, err := f.svc.UpdateProfile(f.ctx, ProfileUpdate{
			PoliceEnabled: true, PoliceNumber: "京公网安备 11010502030123号",
			PoliceLinkTemplate: "https://beian.mps.gov.cn/#/query/webSearch",
		}, f.actorPtr())
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("err = %v, want ErrValidation", err)
		}
		if !strings.Contains(err.Error(), "police_template_requires_code") {
			t.Fatalf("err = %v, 期望指明模板缺 {code}", err)
		}
		if p := f.reloadProfile(t); p.PoliceEnabled {
			t.Fatal("校验失败的更新不得落库")
		}
	})

	t.Run("模板必须是 https", func(t *testing.T) {
		_, err := f.svc.UpdateProfile(f.ctx, ProfileUpdate{PoliceLinkTemplate: "http://beian.mps.gov.cn/{code}"}, f.actorPtr())
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("err = %v, want ErrValidation(police_template_must_be_https)", err)
		}
	})

	t.Run("起始年份越界", func(t *testing.T) {
		bad := 1800
		if _, err := f.svc.UpdateProfile(f.ctx, ProfileUpdate{StartYear: &bad}, f.actorPtr()); !errors.Is(err, ErrValidation) {
			t.Fatalf("err = %v, want ErrValidation(start_year_invalid)", err)
		}
	})

	t.Run("备案号取数字并填充跳转地址", func(t *testing.T) {
		year := 2024
		p, err := f.svc.UpdateProfile(f.ctx, ProfileUpdate{
			ICPEnabled:    true,
			ICPNumber:     "粤ICP备2024000000号",
			PoliceEnabled: true,
			PoliceNumber:  " 京公网安备 11010502030123号 ",
			Hosts: []string{
				"HTTPS://WWW.Example.COM:443/",
				"example.com",
				" Sub.Example.com/ ",
				"",
				"EXAMPLE.COM",
			},
			CompanyName: "示例科技",
			StartYear:   &year,
			Copyright:   I18N{LocaleZhCN: "© 示例科技", "de": "丢弃"},
		}, f.actorPtr())
		if err != nil {
			t.Fatalf("UpdateProfile: %v", err)
		}
		if p.PoliceCode != "11010502030123" {
			t.Fatalf("police_code = %q, want 11010502030123", p.PoliceCode)
		}
		if p.PoliceNumber != "京公网安备 11010502030123号" {
			t.Fatalf("police_number = %q（应仅去首尾空白）", p.PoliceNumber)
		}
		if p.StartYear == nil || *p.StartYear != year || p.CompanyName != "示例科技" {
			t.Fatalf("profile = %+v", p)
		}
		if got := ProfileHosts(p); strings.Join(got, ",") != "example.com,sub.example.com" {
			t.Fatalf("hosts = %v，应小写/去 scheme/去端口/去 www/去重", got)
		}
		stored := f.reloadProfile(t)
		if stored.PoliceCode != "11010502030123" {
			t.Fatalf("落库 police_code = %q", stored.PoliceCode)
		}
		if stored.UpdatedBy == nil || *stored.UpdatedBy != f.actor {
			t.Fatal("updated_by 未记录操作人")
		}

		pl := f.payload(t)
		want := BuildPoliceURL(stored.PoliceLinkTemplate, stored.PoliceNumber)
		if want != "https://beian.mps.gov.cn/#/query/webSearch?code=11010502030123" {
			t.Fatalf("BuildPoliceURL = %q", want)
		}
		if pl.Profile.Police.URL != want {
			t.Fatalf("公开载荷 police.url = %q, want %q", pl.Profile.Police.URL, want)
		}
		if pl.Profile.Police.Number != "京公网安备 11010502030123号" {
			t.Fatalf("公开 police.number = %q", pl.Profile.Police.Number)
		}
		if !pl.Profile.ICP.Enabled || pl.Profile.ICP.URL != "https://beian.miit.gov.cn/" {
			t.Fatalf("公开 icp = %+v", pl.Profile.ICP)
		}
		if pl.Profile.Copyright.StartYear == nil || *pl.Profile.Copyright.StartYear != 2024 {
			t.Fatalf("公开 start_year = %v", pl.Profile.Copyright.StartYear)
		}
		if pl.Profile.Copyright.Text[LocaleZhCN] != "© 示例科技" {
			t.Fatalf("公开版权文案 = %+v", pl.Profile.Copyright.Text)
		}
		for _, l := range Locales {
			if _, ok := pl.Profile.Copyright.Text[l]; !ok {
				t.Fatalf("版权文案必须覆盖全部受支持语言，缺 %s", l)
			}
		}
		if strings.Contains(marshal(t, pl.Profile), "丢弃") {
			t.Fatalf("非受支持语言的文案未被过滤：%+v", pl.Profile.Copyright.Text)
		}
	})

	t.Run("留空模板回落默认值且无备案号时不给跳转", func(t *testing.T) {
		p, err := f.svc.UpdateProfile(f.ctx, ProfileUpdate{PoliceLinkTemplate: "  "}, f.actorPtr())
		if err != nil {
			t.Fatalf("UpdateProfile: %v", err)
		}
		if p.PoliceLinkTemplate != DefaultPoliceLinkTemplate {
			t.Fatalf("模板 = %q, want 默认模板", p.PoliceLinkTemplate)
		}
		if got := f.payload(t); got.Profile.Police.URL != "" {
			t.Fatalf("清空备案号后 police.url = %q, want 空", got.Profile.Police.URL)
		}
	})
}

// ---- 5. 协议发布与历史 ----

// ---- 6. 资质公示（安全关键）----

// TestQRFileLifecycle 覆盖二维码：重编码剥离元数据、ready 即可公开、删渠道不连带删文件。
func TestQRFileLifecycle(t *testing.T) {
	f := newServiceFixture(t)
	src := withPNGTextChunk(t, mustQRPNG(t), "Comment", "secret metadata")

	file, err := f.svc.CreateQRFile(f.ctx, src, f.actorPtr())
	if err != nil {
		t.Fatalf("CreateQRFile: %v", err)
	}
	if file.Status != model.SiteFileStatusReady {
		t.Fatalf("二维码 status = %q, want ready", file.Status)
	}
	stored := f.dataOf(t, file.ObjectKey)
	if bytes.Contains(stored, []byte("secret metadata")) {
		t.Fatal("二维码未剥离输入元数据")
	}
	if bytes.Equal(stored, src) {
		t.Fatal("二维码未重编码")
	}
	if !strings.HasPrefix(file.ObjectKey, "site/qr/") {
		t.Fatalf("object_key = %q", file.ObjectKey)
	}
	if _, data, err := f.svc.PublicFile(f.ctx, file.ID); err != nil {
		t.Fatalf("PublicFile: %v", err)
	} else if !bytes.Equal(data, stored) {
		t.Fatal("公开读取字节不一致")
	}
	if _, err := f.svc.File(f.ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.CreateQRFile(f.ctx, []byte("GIF89a"), f.actorPtr()); !errors.Is(err, ErrUnsupportedImage) {
		t.Fatalf("err = %v, want ErrUnsupportedImage", err)
	}

	ch := f.channel(t, ChannelInput{Platform: PlatformQROnly, QRFileID: &file.ID, Enabled: true})
	if err := f.svc.DeleteChannel(f.ctx, ch.ID); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}
	if _, err := f.svc.File(f.ctx, file.ID); err != nil {
		t.Fatalf("渠道删除后文件应保留: %v", err)
	}
	if n := f.countRows(t, &model.SiteFile{}); n != 1 {
		t.Fatalf("site_files 行数 = %d, want 1", n)
	}
	if got := f.payload(t); len(got.Channels) != 0 {
		t.Fatalf("删除渠道后仍公开：%+v", got.Channels)
	}
}
