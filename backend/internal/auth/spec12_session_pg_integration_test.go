package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// TestIssueSessionOnPostgresWritesDistinctTokenColumns 钉住一个只在真实 Postgres 上暴露的缺陷：
// sessions.refresh_token 是 NOT NULL UNIQUE，插入会话行时若留空串，第一条能过、
// 第二条（任何用户的第二次登录）直接撞 sessions_refresh_token_key，登录变成 500。
// 内存 store 没有唯一约束，只有带 TEST_DATABASE_URL 的集成测能抓到这一类问题。
func TestIssueSessionOnPostgresWritesDistinctTokenColumns(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(NewGORMStore(db), Config{
		Issuer:     "rpicx-spec12-integration",
		PrivateKey: key,
		PublicKey:  &key.PublicKey,
		AccessTTL:  time.Minute,
		RefreshTTL: time.Hour,
		Argon2:     testArgon2Params(),
	})
	if err != nil {
		t.Fatal(err)
	}

	userID := uuid.Nil
	t.Cleanup(func() {
		if userID == uuid.Nil {
			return
		}
		for _, stmt := range []string{
			"DELETE FROM refresh_tokens WHERE user_id = $1",
			"DELETE FROM sessions WHERE user_id = $1",
			"DELETE FROM users WHERE id = $1",
		} {
			if err := db.Exec(stmt, userID).Error; err != nil {
				t.Errorf("清理集成测试数据失败: %v", err)
			}
		}
	})

	email := fmt.Sprintf("spec12-it-%d@invalid.test", time.Now().UnixNano())
	user, _, err := service.RegisterWithMetadata(email, "StrongPass123!", "spec12-it", SessionMetadata{DeviceName: "spec12-it"})
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	userID = user.ID
	if _, err := service.IssueSession(user, SessionMetadata{DeviceName: "spec12-it-2"}); err != nil {
		t.Fatalf("第二次登录建立会话失败（会话行的空令牌列会撞唯一约束）: %v", err)
	}

	var rows []model.Session
	if err := db.Where("user_id = ?", user.ID).Order("created_at").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("会话行数 = %d, 期望 2", len(rows))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if hash := strings.TrimSpace(row.RefreshToken); len(hash) != 64 {
			t.Fatalf("sessions.refresh_token 不是 64 位令牌哈希: %q", row.RefreshToken)
		}
		if row.CurrentTokenHash == nil || len(strings.TrimSpace(*row.CurrentTokenHash)) != 64 {
			t.Fatalf("sessions.current_token_hash 未写入: %v", row.CurrentTokenHash)
		}
		if seen[row.RefreshToken] {
			t.Fatal("两条会话共用了同一个 refresh_token")
		}
		seen[row.RefreshToken] = true
	}
}
