package siteinfo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// FileStore 是公示图片的持久存储（生产实现落对象存储；测试用内存实现）。
type FileStore interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

var (
	ErrNotFound   = errors.New("not found")
	ErrValidation = errors.New("validation error")
	ErrConflict   = errors.New("conflict")
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9\-]{1,118}$`)

// Service 聚合 Spec 13 的全部读写逻辑；公开载荷带进程内缓存，后台写入后主动失效。
type Service struct {
	db    *gorm.DB
	files FileStore
	wm    *Watermarker
	ttl   time.Duration

	mu           sync.RWMutex
	cache        *PublicPayload
	cachedAt     time.Time
	onInvalidate []func()
}

func NewService(db *gorm.DB, files FileStore, wm *Watermarker) *Service {
	return &Service{db: db, files: files, wm: wm, ttl: time.Minute}
}

// Invalidate 在后台写入后调用：下一次公开读取会重建载荷。
// OnInvalidate 注册"公开载荷已失效"回调，用于刷新依赖站点配置的预生成静态内容
// （如违规拦截页上的申诉入口）。回调在管理员写入路径上同步执行，频率极低；
// 单个回调 panic 不外溢，免得把一次成功的配置写入变成 500。
func (s *Service) OnInvalidate(fn func()) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.onInvalidate = append(s.onInvalidate, fn)
	s.mu.Unlock()
}

// Invalidate 丢弃进程内缓存；回调在锁外执行，因为监听方通常要再读一次公开载荷。
func (s *Service) Invalidate() {
	s.mu.Lock()
	s.cache = nil
	listeners := s.onInvalidate
	s.mu.Unlock()
	for _, fn := range listeners {
		func() {
			defer func() { _ = recover() }()
			fn()
		}()
	}
}

// ---- JSON 辅助 ----

func i18nJSON(m I18N) datatypes.JSON {
	if len(m) == 0 {
		return datatypes.JSON([]byte(`{}`))
	}
	raw, _ := json.Marshal(m)
	return datatypes.JSON(raw)
}

func parseI18N(raw datatypes.JSON) I18N {
	out := I18N{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func listJSON(list []string) datatypes.JSON {
	if len(list) == 0 {
		return datatypes.JSON([]byte(`[]`))
	}
	raw, _ := json.Marshal(list)
	return datatypes.JSON(raw)
}

func parseList(raw datatypes.JSON) []string {
	out := []string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func sanitizeText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
	if len(s) > max {
		s = s[:max]
	}
	return s
}

func sanitizeI18N(m I18N, max int) I18N {
	out := I18N{}
	for _, l := range Locales {
		if v, ok := m[l]; ok && strings.TrimSpace(v) != "" {
			out[l] = sanitizeText(v, max)
		}
	}
	return out
}

func randomKey(prefix, ext string) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return prefix + uuid.NewString() + ext
	}
	return prefix + hex.EncodeToString(buf) + ext
}

func extFor(contentType string) string {
	switch contentType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	default:
		return ".bin"
	}
}

// ---- 站点备案/版权 ----

func (s *Service) Profile(ctx context.Context) (*model.SiteProfile, error) {
	var p model.SiteProfile
	err := s.db.WithContext(ctx).First(&p, "id = ?", 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		p = model.SiteProfile{ID: 1, PoliceLinkTemplate: DefaultPoliceLinkTemplate, Hosts: datatypes.JSON([]byte(`[]`)), CopyrightI18N: datatypes.JSON([]byte(`{}`))}
		if err := s.db.WithContext(ctx).Create(&p).Error; err != nil {
			return nil, err
		}
		return &p, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// DefaultPoliceLinkTemplate 依据公安备案平台现行悬挂代码形式预置；备案成功后请以平台给出的
// 代码为准在后台核对（交付文档中有核对步骤）。
const DefaultPoliceLinkTemplate = "https://beian.mps.gov.cn/#/query/webSearch?code={code}"

type ProfileUpdate struct {
	ICPEnabled         bool
	ICPNumber          string
	PoliceEnabled      bool
	PoliceNumber       string
	PoliceLinkTemplate string
	Hosts              []string
	CompanyName        string
	StartYear          *int
	Copyright          I18N
}

func (s *Service) UpdateProfile(ctx context.Context, in ProfileUpdate, actor *uuid.UUID) (*model.SiteProfile, error) {
	template := strings.TrimSpace(in.PoliceLinkTemplate)
	if template == "" {
		template = DefaultPoliceLinkTemplate
	}
	if !strings.Contains(template, "{code}") {
		return nil, fmt.Errorf("%w: police_template_requires_code", ErrValidation)
	}
	if _, err := ValidateHTTPSLink(strings.ReplaceAll(template, "{code}", "1")); err != nil {
		return nil, fmt.Errorf("%w: police_template_must_be_https", ErrValidation)
	}
	year := in.StartYear
	if year != nil && (*year < 1900 || *year > 2200) {
		return nil, fmt.Errorf("%w: start_year_invalid", ErrValidation)
	}
	p, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}
	p.ICPEnabled = in.ICPEnabled
	p.ICPNumber = sanitizeText(in.ICPNumber, 300)
	p.PoliceEnabled = in.PoliceEnabled
	p.PoliceNumber = sanitizeText(in.PoliceNumber, 300)
	p.PoliceCode = ExtractDigits(p.PoliceNumber)
	p.PoliceLinkTemplate = sanitizeText(template, 500)
	p.Hosts = listJSON(SanitizeHosts(in.Hosts))
	p.CompanyName = sanitizeText(in.CompanyName, 200)
	p.StartYear = year
	p.CopyrightI18N = i18nJSON(sanitizeI18N(in.Copyright, 500))
	p.UpdatedBy = actor
	if err := s.db.WithContext(ctx).Save(p).Error; err != nil {
		return nil, err
	}
	s.Invalidate()
	return p, nil
}

// ---- 联系渠道 ----

type ChannelInput struct {
	Platform        string
	Value           string
	CanonicalURL    string
	QRFileID        *uuid.UUID
	Enabled         bool
	ShowOn          []string
	Locales         []string
	TitleI18N       I18N
	DescriptionI18N I18N
}

func (s *Service) ListChannels(ctx context.Context) ([]model.ContactChannel, error) {
	var items []model.ContactChannel
	if err := s.db.WithContext(ctx).Order("sort_order ASC, created_at ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) validateChannel(ctx context.Context, in ChannelInput) (string, string, error) {
	value, canonical, err := NormalizeChannel(in.Platform, in.Value)
	if err != nil {
		return "", "", err
	}
	if in.Platform == PlatformCustomLink && in.CanonicalURL != "" {
		canonical, err = ValidateHTTPSLink(in.CanonicalURL)
		if err != nil {
			return "", "", err
		}
	}
	if in.QRFileID != nil {
		var f model.SiteFile
		if err := s.db.WithContext(ctx).First(&f, "id = ?", *in.QRFileID).Error; err != nil {
			return "", "", fmt.Errorf("%w: qr_file_not_found", ErrValidation)
		}
		if f.Kind != model.SiteFileKindQR {
			return "", "", fmt.Errorf("%w: qr_file_wrong_kind", ErrValidation)
		}
	}
	return value, canonical, nil
}

func channelFromInput(in ChannelInput, value, canonical string) *model.ContactChannel {
	showOn := ValidShowOnList(in.ShowOn)
	if len(showOn) == 0 {
		showOn = []string{ShowOnContactPage}
	}
	return &model.ContactChannel{
		Platform:        in.Platform,
		Value:           value,
		CanonicalURL:    canonical,
		QRFileID:        in.QRFileID,
		Enabled:         in.Enabled,
		ShowOn:          listJSON(showOn),
		Locales:         listJSON(ValidLocales(in.Locales)),
		TitleI18N:       i18nJSON(sanitizeI18N(in.TitleI18N, 120)),
		DescriptionI18N: i18nJSON(sanitizeI18N(in.DescriptionI18N, 500)),
	}
}

func (s *Service) CreateChannel(ctx context.Context, in ChannelInput, actor *uuid.UUID) (*model.ContactChannel, error) {
	value, canonical, err := s.validateChannel(ctx, in)
	if err != nil {
		return nil, err
	}
	ch := channelFromInput(in, value, canonical)
	ch.CreatedBy = actor
	ch.UpdatedBy = actor
	var max struct{ Max *int }
	_ = s.db.WithContext(ctx).Model(&model.ContactChannel{}).Select("MAX(sort_order) AS max").Scan(&max).Error
	if max.Max != nil {
		ch.SortOrder = *max.Max + 1
	}
	if err := s.db.WithContext(ctx).Create(ch).Error; err != nil {
		return nil, err
	}
	s.Invalidate()
	return ch, nil
}

func (s *Service) UpdateChannel(ctx context.Context, id uuid.UUID, in ChannelInput, actor *uuid.UUID) (*model.ContactChannel, error) {
	var existing model.ContactChannel
	if err := s.db.WithContext(ctx).First(&existing, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	value, canonical, err := s.validateChannel(ctx, in)
	if err != nil {
		return nil, err
	}
	updated := channelFromInput(in, value, canonical)
	existing.Platform = updated.Platform
	existing.Value = updated.Value
	existing.CanonicalURL = updated.CanonicalURL
	existing.QRFileID = updated.QRFileID
	existing.Enabled = updated.Enabled
	existing.ShowOn = updated.ShowOn
	existing.Locales = updated.Locales
	existing.TitleI18N = updated.TitleI18N
	existing.DescriptionI18N = updated.DescriptionI18N
	existing.UpdatedBy = actor
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	s.Invalidate()
	return &existing, nil
}

func (s *Service) DeleteChannel(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Delete(&model.ContactChannel{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	s.Invalidate()
	return nil
}

func (s *Service) ReorderChannels(ctx context.Context, ids []uuid.UUID) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i, id := range ids {
			if err := tx.Model(&model.ContactChannel{}).Where("id = ?", id).Update("sort_order", i).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.Invalidate()
	}
	return err
}

// ---- 协议与政策 ----

func (s *Service) CreateQRFile(ctx context.Context, src []byte, actor *uuid.UUID) (*model.SiteFile, error) {
	result, err := s.wm.NormalizeQRImage(src)
	if err != nil {
		return nil, err
	}
	key := randomKey("site/qr/", extFor(result.ContentType))
	if err := s.files.Put(ctx, key, result.Data, result.ContentType); err != nil {
		return nil, err
	}
	file := &model.SiteFile{
		Kind:        model.SiteFileKindQR,
		Status:      model.SiteFileStatusReady,
		ObjectKey:   key,
		ContentType: result.ContentType,
		Width:       result.Width,
		Height:      result.Height,
		SizeBytes:   int64(len(result.Data)),
		Source:      "upload",
		CreatedBy:   actor,
	}
	if err := s.db.WithContext(ctx).Create(file).Error; err != nil {
		return nil, err
	}
	s.Invalidate()
	return file, nil
}

func (s *Service) File(ctx context.Context, id uuid.UUID) (*model.SiteFile, error) {
	var f model.SiteFile
	if err := s.db.WithContext(ctx).First(&f, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &f, nil
}

// ReadFile 读取文件字节（调用方负责鉴权：公开读取只允许 ready 状态）。
func (s *Service) ReadFile(ctx context.Context, f *model.SiteFile) ([]byte, error) {
	if f.ObjectKey == "" {
		return nil, ErrNotFound
	}
	return s.files.Get(ctx, f.ObjectKey)
}

// PublicFile 公开访问：只允许已发布（ready）的文件。
func (s *Service) PublicFile(ctx context.Context, id uuid.UUID) (*model.SiteFile, []byte, error) {
	f, err := s.File(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if f.Status != model.SiteFileStatusReady {
		return nil, nil, ErrNotFound
	}
	data, err := s.ReadFile(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	return f, data, nil
}

// ---- 公开载荷 ----

type PublicLinkSection struct {
	Enabled bool   `json:"enabled"`
	Number  string `json:"number"`
	URL     string `json:"url"`
}

type PublicCopyright struct {
	Company   string            `json:"company"`
	StartYear *int              `json:"start_year,omitempty"`
	Text      map[string]string `json:"text"`
}

type PublicProfile struct {
	ICP       PublicLinkSection `json:"icp"`
	Police    PublicLinkSection `json:"police"`
	Hosts     []string          `json:"hosts"`
	Copyright PublicCopyright   `json:"copyright"`
}

// PublicChannel 只包含可公开字段（无创建人、无对象键等后台信息）；
// title/description 已按「管理员文案 → 平台预设」合并为四语映射。
type PublicChannel struct {
	ID              string            `json:"id"`
	Platform        string            `json:"platform"`
	Value           string            `json:"value"`
	URL             string            `json:"url"`
	QRURL           string            `json:"qr_url"`
	ShowOn          []string          `json:"show_on"`
	Locales         []string          `json:"locales"`
	TitleI18N       map[string]string `json:"title_i18n"`
	DescriptionI18N map[string]string `json:"description_i18n"`
}

type PublicPayload struct {
	Profile  PublicProfile   `json:"profile"`
	Channels []PublicChannel `json:"channels"`
}

func mergePreset(stored I18N, preset I18N) map[string]string {
	out := map[string]string{}
	for _, l := range Locales {
		if v := stored[l]; v != "" {
			out[l] = v
			continue
		}
		if preset != nil {
			out[l] = preset[l]
		}
	}
	return out
}

// PublicPayload 返回公开站点信息；进程内缓存 60s，后台写入后主动失效。
func (s *Service) PublicPayload(ctx context.Context) (*PublicPayload, error) {
	s.mu.RLock()
	if s.cache != nil && time.Since(s.cachedAt) < s.ttl {
		cached := *s.cache
		s.mu.RUnlock()
		return &cached, nil
	}
	s.mu.RUnlock()

	payload, err := s.buildPublicPayload(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache = payload
	s.cachedAt = time.Now()
	s.mu.Unlock()
	return payload, nil
}

func (s *Service) buildPublicPayload(ctx context.Context) (*PublicPayload, error) {
	profile, err := s.Profile(ctx)
	if err != nil {
		return nil, err
	}
	channels, err := s.ListChannels(ctx)
	if err != nil {
		return nil, err
	}

	out := &PublicPayload{
		Profile: PublicProfile{
			ICP: PublicLinkSection{
				Enabled: profile.ICPEnabled,
				Number:  profile.ICPNumber,
				URL:     "https://beian.miit.gov.cn/",
			},
			Police: PublicLinkSection{
				Enabled: profile.PoliceEnabled,
				Number:  profile.PoliceNumber,
				URL:     BuildPoliceURL(profile.PoliceLinkTemplate, profile.PoliceNumber),
			},
			Hosts: parseList(profile.Hosts),
			Copyright: PublicCopyright{
				Company:   profile.CompanyName,
				StartYear: profile.StartYear,
				Text:      mergePreset(nil, parseI18N(profile.CopyrightI18N)),
			},
		},
		Channels: []PublicChannel{},
	}

	for _, ch := range channels {
		if !ch.Enabled {
			continue
		}
		preset, _ := Preset(ch.Platform)
		pub := PublicChannel{
			ID:              ch.ID.String(),
			Platform:        ch.Platform,
			Value:           ch.Value,
			URL:             ch.CanonicalURL,
			ShowOn:          parseList(ch.ShowOn),
			Locales:         parseList(ch.Locales),
			TitleI18N:       mergePreset(parseI18N(ch.TitleI18N), preset.TitleI18N),
			DescriptionI18N: mergePreset(parseI18N(ch.DescriptionI18N), preset.DescriptionI18N),
		}
		if ch.QRFileID != nil {
			pub.QRURL = "/api/v1/site-files/" + ch.QRFileID.String()
		}
		out.Channels = append(out.Channels, pub)
	}

	return out, nil
}

// ProfileHosts 解析备案展示主机名列表（水印默认文案取第一个域名）。
func ProfileHosts(p *model.SiteProfile) []string { return parseList(p.Hosts) }
