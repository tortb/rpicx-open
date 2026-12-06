package urlban

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// Spec 17-1：审核违规与手动封禁统一进 url_bans，且「手动优先、自动幂等」。

const spec17Table = `CREATE TABLE url_bans (
	id TEXT PRIMARY KEY,
	pattern_type TEXT NOT NULL,
	source TEXT NOT NULL DEFAULT 'manual_url',
	asset_id TEXT,
	moderation_info TEXT NOT NULL DEFAULT '',
	pattern TEXT NOT NULL,
	reason TEXT NOT NULL DEFAULT '',
	banned_by TEXT NOT NULL DEFAULT '',
	banned_at DATETIME NOT NULL,
	expires_at DATETIME,
	lifted_at DATETIME,
	lifted_by TEXT NOT NULL DEFAULT ''
)`

func newSpec17Service(t *testing.T) (*Service, *fakeCache) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(spec17Table).Error; err != nil {
		t.Fatal(err)
	}
	cache := newFakeCache()
	svc, err := NewService(db, cache)
	if err != nil {
		t.Fatal(err)
	}
	return svc, cache
}

// lookupStub 是 AssetLookup 的测试替身：只关心「资源 → 对象路径」。
type lookupStub map[uuid.UUID]string

func (l lookupStub) ObjectKey(_ context.Context, assetID uuid.UUID) (string, error) {
	return l[assetID], nil
}

func countRows(t *testing.T, svc *Service) int64 {
	t.Helper()
	var n int64
	if err := svc.db.Model(&model.UrlBan{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// TestModerationBlockSinkBansOnce 违规判定即刻落封禁事实：来源、关联资源、审核摘要齐备，
// 访问路径被拦；重复回调（同一结果再来一次）不会叠加记录，也不改写首次的处置信息。
func TestModerationBlockSinkBansOnce(t *testing.T) {
	ctx := context.Background()
	svc, cache := newSpec17Service(t)
	assetID := uuid.New()
	sink := svc.ModerationBlockSink(lookupStub{assetID: "acme/2026/violation.png"})

	if err := sink(ctx, assetID, "aliyun-callback", "porn:0.98"); err != nil {
		t.Fatalf("首次违规封禁应成功，err=%v", err)
	}
	m, err := svc.Check(ctx, "acme/2026/violation.png")
	if err != nil || m == nil {
		t.Fatalf("违规对象应被拦住，match=%v err=%v", m, err)
	}
	var row model.UrlBan
	if err := svc.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Source != model.UrlBanSourceAutoModeration {
		t.Fatalf("来源应为审核自动，实际 %q", row.Source)
	}
	if row.AssetID == nil || *row.AssetID != assetID {
		t.Fatalf("应关联资源 ID，实际 %v", row.AssetID)
	}
	if row.ModerationInfo == "" {
		t.Fatalf("应留存审核类别与置信信息")
	}
	if row.BannedBy != "moderation:aliyun-callback" {
		t.Fatalf("操作人应标明审核来源，实际 %q", row.BannedBy)
	}

	// 重复回调：既不再写一条，也不刷新首次的 banned_at。
	firstBannedAt := row.BannedAt
	time.Sleep(time.Millisecond)
	if err := sink(ctx, assetID, "aliyun-callback", "porn:0.98"); err != nil {
		t.Fatalf("重复回调应幂等，err=%v", err)
	}
	if n := countRows(t, svc); n != 1 {
		t.Fatalf("重复回调不应叠加记录，行数=%d", n)
	}
	if err := svc.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !row.BannedAt.Equal(firstBannedAt) {
		t.Fatalf("重复回调不应改写封禁时间：%v → %v", firstBannedAt, row.BannedAt)
	}
	// 快照同步到共享层，多节点即刻可见。
	snapshot, err := cache.Get(ctx, cacheKeyAll)
	if err != nil || snapshot == "" {
		t.Fatalf("生效封禁应写入共享快照，len=%d err=%v", len(snapshot), err)
	}
}

// TestManualBanOutranksModeration 手动封禁优先：管理员已封的目标不被审核改写，
// 审核也不得把「已被手动封禁」的处置记录换成系统原因。
func TestManualBanOutranksModeration(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSpec17Service(t)
	assetID := uuid.New()
	const objectKey = "acme/2026/manual.png"

	manual, err := svc.Create(ctx, CreateInput{
		PatternType: model.UrlBanObjectKey, Pattern: objectKey, Reason: "管理员举报处置",
	}, "admin-1")
	if err != nil {
		t.Fatal(err)
	}

	sink := svc.ModerationBlockSink(lookupStub{assetID: objectKey})
	if err := sink(ctx, assetID, "aliyun-callback", "porn:0.91"); err != nil {
		t.Fatalf("审核联动封禁应静默命中已有封禁，err=%v", err)
	}
	if n := countRows(t, svc); n != 1 {
		t.Fatalf("不应产生第二条记录，行数=%d", n)
	}
	var got model.UrlBan
	if err := svc.db.First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Reason != manual.Reason || got.BannedBy != "admin-1" {
		t.Fatalf("手动封禁的原因与操作人不得被审核改写：%q / %q", got.Reason, got.BannedBy)
	}

	// 即使绕过 sink 直接提交自动封禁，也要守住同一条不变量。
	if _, err := svc.Create(ctx, CreateInput{
		PatternType: model.UrlBanObjectKey, Pattern: objectKey,
		Reason: "审核自动", Source: model.UrlBanSourceAutoModeration,
	}, "moderation:aliyun-polling"); err != nil {
		t.Fatal(err)
	}
	if err := svc.db.First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Source != model.UrlBanSourceManualURL || got.Reason != "管理员举报处置" {
		t.Fatalf("自动封禁不得覆盖手动记录，实际 source=%q reason=%q", got.Source, got.Reason)
	}
}

// TestLiftRestoresAccessThenModerationRebans 手动解封即刻放行（保留历史行）；
// 解封后若审核仍判违规，可以重新封禁——不能因为「历史上封过」而永久失效。
func TestLiftRestoresAccessThenModerationRebans(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSpec17Service(t)
	assetID := uuid.New()
	const objectKey = "acme/2026/review.png"
	sink := svc.ModerationBlockSink(lookupStub{assetID: objectKey})

	if err := sink(ctx, assetID, "aliyun-callback", "illegal:0.99"); err != nil {
		t.Fatal(err)
	}
	var row model.UrlBan
	if err := svc.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Lift(ctx, row.ID, "admin-2"); err != nil {
		t.Fatal(err)
	}
	if m, err := svc.Check(ctx, objectKey); err != nil || m != nil {
		t.Fatalf("解封后应放行，match=%v err=%v", m, err)
	}
	if n := countRows(t, svc); n != 1 {
		t.Fatalf("解封是软解除，历史应保留，行数=%d", n)
	}

	// 再次判违规：应重新生效一条。
	if err := sink(ctx, assetID, "aliyun-callback", "illegal:0.99"); err != nil {
		t.Fatalf("解封后重新封禁应成功，err=%v", err)
	}
	if n := countRows(t, svc); n != 2 {
		t.Fatalf("重新封禁应新增记录，行数=%d", n)
	}
	if m, err := svc.Check(ctx, objectKey); err != nil || m == nil {
		t.Fatalf("重新封禁后应再次拦住，match=%v err=%v", m, err)
	}
}

// TestModerationBlockSinkSurfacesErrors 封禁失败必须回报错，不能静默放行违规内容。
func TestModerationBlockSinkSurfacesErrors(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSpec17Service(t)
	missing := uuid.New()
	sink := svc.ModerationBlockSink(lookupStub{})
	if err := sink(ctx, missing, "aliyun-callback", "porn:0.9"); err == nil {
		t.Fatalf("资源缺少对象路径时应返回错误")
	}
	if err := sink(ctx, uuid.Nil, "aliyun-callback", "porn:0.9"); err == nil {
		t.Fatalf("缺少资源 ID 时应返回错误")
	}
	if n := countRows(t, svc); n != 0 {
		t.Fatalf("失败路径不应留下封禁记录，行数=%d", n)
	}
}
