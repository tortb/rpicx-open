package handler

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/security"
)

func newAssetGateDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ddl := `CREATE TABLE assets (id TEXT PRIMARY KEY, user_id TEXT, object_key TEXT NOT NULL DEFAULT '',
		moderation_status TEXT NOT NULL DEFAULT 'pending-review', deleted_at DATETIME)`
	if err := db.Exec(ddl).Error; err != nil {
		t.Fatalf("ddl: %v", err)
	}
	return db
}

func insertAsset(t *testing.T, db *gorm.DB, userID uuid.UUID, objectKey, status string, deleted bool) {
	t.Helper()
	var deletedAt any
	if deleted {
		deletedAt = "2026-10-01 00:00:00"
	}
	err := db.Exec(`INSERT INTO assets (id, user_id, object_key, moderation_status, deleted_at) VALUES (?, ?, ?, ?, ?)`,
		uuid.NewString(), userID.String(), objectKey, status, deletedAt).Error
	if err != nil {
		t.Fatal(err)
	}
}

// S-53① 回归：objectKeysApproved 按 object_key 分组判定「同一物理文件的全部资产都过审」。
// 空 object_key 不是一份物理文件，而会把所有无 key 记录并成一组：原实现下
// 甲用户一条 pending 的无 key 记录就能把乙用户的同类记录一起判死（判定跨账号耦合）。
// 修复后空 key 一律不参与分组、并按「不可服务」处理。
func TestObjectKeysApprovedIgnoresEmptyObjectKey(t *testing.T) {
	db := newAssetGateDB(t)
	userA, userB := uuid.New(), uuid.New()
	// 甲：一条无 key 且未过审；乙：一条无 key 且已过审 —— 两者不该互相影响
	insertAsset(t, db, userA, "", "pending-review", false)
	insertAsset(t, db, userB, "", security.ModerationApproved, false)
	// 正常的两个 key 作为对照，确认分组判定本身仍然生效
	insertAsset(t, db, userA, "a/1.png", security.ModerationApproved, false)
	insertAsset(t, db, userA, "a/1.png", "blocked", true) // 回收站里的同文件违规记录仍要拦
	insertAsset(t, db, userB, "b/1.png", security.ModerationApproved, false)

	approved, err := objectKeysApproved(context.Background(), db, []string{"", "   ", "a/1.png", "b/1.png", "b/1.png"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := approved[""]; ok {
		t.Fatalf("空 object_key 不得参与判定（会让跨账号记录并成一组）：%v", approved)
	}
	if ok, err := objectKeyApproved(context.Background(), db, ""); err != nil || ok {
		t.Fatalf("空 key 必须按不可服务处理（fail-closed）：ok=%v err=%v", ok, err)
	}
	// 对照：同一物理文件存在 blocked 记录（含回收站）时整体拒绝，全部过审时放行 —— 口径不变
	if approved["a/1.png"] {
		t.Error("同一 object_key 下有 blocked 记录时必须整体拒绝")
	}
	if !approved["b/1.png"] {
		t.Error("已过审的物理文件必须仍可服务")
	}
}
