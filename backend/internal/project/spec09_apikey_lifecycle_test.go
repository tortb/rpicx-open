package project

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rpicx-open/backend/internal/model"
)

// S-32 回归：项目 API Key 的生命周期治理 —— 数量上限、可选过期、过期即失效。
// 原实现永不过期、签发无上限、重复生成不失效旧 Key：泄露后的清点与轮换无从下手。
func TestIssueAPIKeyLifecycle(t *testing.T) {
	svc, db, owner, projectID := newTestService(t)
	if err := db.Exec(`CREATE TABLE users (id BLOB PRIMARY KEY, banned_at DATETIME, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, owner).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// 1) 默认（0 天）：永不过期，既有用法完全不变
	rawDefault, itemDefault, err := svc.IssueAPIKey(ctx, projectID, owner, "长期", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if itemDefault.ExpiresAt != nil {
		t.Fatalf("0 天应表示永不过期，实际 expires_at=%v", itemDefault.ExpiresAt)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, rawDefault, "read"); err != nil {
		t.Fatalf("永不过期的 Key 必须可用: %v", err)
	}

	// 2) 指定有效期：有效期内可用
	rawTTL, itemTTL, err := svc.IssueAPIKey(ctx, projectID, owner, "短效", []string{"read"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if itemTTL.ExpiresAt == nil || !itemTTL.ExpiresAt.After(time.Now()) {
		t.Fatalf("1 天有效期应落在未来，实际 %v", itemTTL.ExpiresAt)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, rawTTL, "read"); err != nil {
		t.Fatalf("有效期内必须可用: %v", err)
	}

	// 3) 过期即失效（直接改库到过去，避免测试等待）
	if err := db.Model(&model.ProjectAPIKey{}).Where("key_hash = ?", hashAPIKey(rawTTL)).
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, rawTTL, "read"); !errors.Is(err, ErrAPIKeyExpired) {
		t.Fatalf("过期 Key 必须被拒且错误可辨识，实际 %v", err)
	}

	// 4) 数量上限：把有效数量补满后拒绝继续签发
	issued := 0
	for i := 0; i < MaxActiveAPIKeysPerProject+5; i++ {
		_, _, err := svc.IssueAPIKey(ctx, projectID, owner, "批量", []string{"read"}, 0)
		if errors.Is(err, ErrAPIKeyLimit) {
			break
		}
		if err != nil {
			t.Fatalf("第 %d 个: %v", i, err)
		}
		issued++
	}
	// 当前有效数 = 1（长期）+ 新签发；受上限约束后总有效数必须恰为上限
	if issued != MaxActiveAPIKeysPerProject-1 {
		t.Fatalf("上限前应还能签发 %d 个，实际 %d", MaxActiveAPIKeysPerProject-1, issued)
	}
	if _, _, err := svc.IssueAPIKey(ctx, projectID, owner, "超限", []string{"read"}, 0); !errors.Is(err, ErrAPIKeyLimit) {
		t.Fatalf("超过上限必须被拒，实际 %v", err)
	}

	// 5) 撤销腾出名额：撤销后可以重新签发（上限统计只算「有效」的 Key）
	if err := svc.RevokeAPIKey(ctx, projectID, itemDefault.ID, owner); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.IssueAPIKey(ctx, projectID, owner, "腾位", []string{"read"}, 0); err != nil {
		t.Fatalf("撤销后应能重新签发: %v", err)
	}

	// 6) 有效期入参范围校验
	if _, _, err := svc.IssueAPIKey(ctx, projectID, owner, "负数", []string{"read"}, -1); err == nil {
		t.Fatal("负的有效期必须被拒")
	}
	if _, _, err := svc.IssueAPIKey(ctx, projectID, owner, "超长", []string{"read"}, MaxAPIKeyLifetimeDays+1); err == nil {
		t.Fatal("超过最大有效期必须被拒")
	}
}
