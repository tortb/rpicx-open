package urlban

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/rpicx-open/backend/internal/model"
)

func TestNormalizePattern(t *testing.T) {
	cases := []struct {
		pt   string
		in   string
		want string
	}{
		// 项目前缀总是补/保留结尾斜杠，避免误伤 "slug2/" 这类同前缀项目
		{model.UrlBanProjectPrefix, "acme", "acme/"},
		{model.UrlBanProjectPrefix, "/acme/", "acme/"},
		{model.UrlBanProjectPrefix, "acme/", "acme/"},
		// 精确路径/对象 key 去掉首斜杠即可
		{model.UrlBanExactPath, "/s/abc", "s/abc"},
		{model.UrlBanObjectKey, "acme/2024/pic.png", "acme/2024/pic.png"},
	}
	for _, c := range cases {
		if got := normalizePattern(c.pt, c.in); got != c.want {
			t.Fatalf("%s %q → %q，期望 %q", c.pt, c.in, got, c.want)
		}
	}
}

func TestPatternKeyStable(t *testing.T) {
	a := patternKey(model.UrlBanObjectKey, "acme/pic.png")
	b := patternKey(model.UrlBanObjectKey, "acme/pic.png")
	c := patternKey(model.UrlBanExactPath, "acme/pic.png")
	if a != b {
		t.Fatalf("相同目标应得到相同 key：%q vs %q", a, b)
	}
	if a == c {
		t.Fatalf("不同粒度的相同字符串不应碰撞：%q", a)
	}
	if !strings.HasPrefix(a, "ban:") {
		t.Fatalf("key 应以 ban: 前缀开头，实际 %q", a)
	}
}

// fakeCache 内存版 Redis 适配，验证「节点读共享层」的行为而不依赖真实 Redis。
type fakeCache struct {
	mu   sync.Mutex
	data map[string]string
}

func newFakeCache() *fakeCache { return &fakeCache{data: map[string]string{}} }

func (c *fakeCache) Get(_ context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.data[key], nil
}
func (c *fakeCache) Set(_ context.Context, key, value string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key] = value
	return nil
}
func (c *fakeCache) Del(_ context.Context, keys ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range keys {
		delete(c.data, k)
	}
	return nil
}

// TestCheckMatchesFromSharedCache 验证命中判定完全基于共享快照：
// 网关不必查库即可判断精确路径、对象 key 与项目前缀三种粒度。
func TestCheckMatchesFromSharedCache(t *testing.T) {
	cache := newFakeCache()
	entries := []Entry{
		{PatternType: model.UrlBanProjectPrefix, Pattern: "acme/"},
		{PatternType: model.UrlBanObjectKey, Pattern: "acme/2024/seized.png"},
		{PatternType: model.UrlBanExactPath, Pattern: "s/reported-token"},
	}
	raw, _ := json.Marshal(entries)
	_ = cache.Set(context.Background(), cacheKeyAll, string(raw), 0)
	_ = cache.Set(context.Background(), cacheKeyVersion, "v1", 0)

	s := &Service{cache: cache, now: time.Now}
	ctx := context.Background()

	// 项目前缀：同项目下的任意对象都应命中
	if m, err := s.Check(ctx, "acme/anything/else.jpg"); err != nil || m == nil {
		t.Fatalf("项目前缀应命中，match=%v err=%v", m, err)
	}
	// 不应误伤同前缀字符串的其他项目
	if m, _ := s.Check(ctx, "acme2/pic.jpg"); m != nil {
		t.Fatalf("不应命中 acme2/，实际 %v", m)
	}
	if m, _ := s.Check(ctx, "s/reported-token"); m == nil {
		t.Fatalf("精确路径应命中")
	}
	if m, _ := s.Check(ctx, "acme/2024/seized.png"); m == nil {
		t.Fatalf("对象 key 应命中")
	}
	// acme/ 下整个前缀都被封禁，其他项目的同名对象不受影响
	if m, _ := s.Check(ctx, "other-project/2024/safe.png"); m != nil {
		t.Fatalf("其他项目不应命中，实际 %v", m)
	}
}

// TestCheckSkipsExpired 验证过期封禁不参与匹配（Redis 快照可能残留过期项）。
func TestCheckSkipsExpired(t *testing.T) {
	cache := newFakeCache()
	past := time.Now().Add(-time.Hour)
	raw, _ := json.Marshal([]Entry{{PatternType: model.UrlBanExactPath, Pattern: "s/old", ExpiresAt: &past}})
	_ = cache.Set(context.Background(), cacheKeyAll, string(raw), 0)
	s := &Service{cache: cache, now: time.Now}
	if m, _ := s.Check(context.Background(), "s/old"); m != nil {
		t.Fatalf("已过期封禁不应命中，实际 %v", m)
	}
}

func openUrlBanTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// TestCreateLiftSyncsCache 验证「写库同时同步 Redis、解封同时清理」这条多节点一致性要求。
func TestCreateLiftSyncsCache(t *testing.T) {
	db := openUrlBanTestDB(t)
	cache := newFakeCache()
	svc, err := NewService(db, cache)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pattern := "itest-" + time.Now().Format("150405.000") + "/seized.png"
	t.Cleanup(func() { db.Where("pattern = ?", pattern).Delete(&model.UrlBan{}) })

	row, err := svc.Create(ctx, CreateInput{PatternType: model.UrlBanObjectKey, Pattern: pattern, Reason: "集成测试"}, "system")
	if err != nil {
		t.Fatal(err)
	}
	// 单条 key 与整体快照都应写入共享层
	if v, _ := cache.Get(ctx, patternKey(row.PatternType, row.Pattern)); v == "" {
		t.Fatalf("应写入单条 ban:{hash} 缓存")
	}
	if v, _ := cache.Get(ctx, cacheKeyVersion); v == "" {
		t.Fatalf("应推进版本号")
	}
	if m, err := svc.Check(ctx, pattern); err != nil || m == nil {
		t.Fatalf("封禁后应命中，match=%v err=%v", m, err)
	}

	if _, err := svc.Lift(ctx, row.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if v, _ := cache.Get(ctx, patternKey(row.PatternType, row.Pattern)); v != "" {
		t.Fatalf("解封后必须清理单条缓存，实际仍存在")
	}
	if m, err := svc.Check(ctx, pattern); err != nil || m != nil {
		t.Fatalf("解封后不应再命中，match=%v err=%v", m, err)
	}
}
