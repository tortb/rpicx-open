package project

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A7 回归：项目 API Key 的可用性必须绑定「账号仍然有效」。
// SetBan 只吊销会话/refresh token，若不复核 banned_at，被封禁用户可凭既有 Key 继续读写。
func TestAuthenticateAPIKeyRejectsBannedOwner(t *testing.T) {
	svc, db, owner, projectID := newTestService(t)
	if err := db.Exec(`CREATE TABLE users (id BLOB PRIMARY KEY, banned_at DATETIME, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, owner).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	raw, _, err := svc.IssueAPIKey(ctx, projectID, owner, "ci", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, raw, "read"); err != nil {
		t.Fatalf("active owner's key must work: %v", err)
	}

	bannedAt := time.Now().UTC()
	if err := db.Exec(`UPDATE users SET banned_at = ? WHERE id = ?`, bannedAt, owner).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, raw, "read"); !errors.Is(err, ErrNoAccess) {
		t.Fatalf("banned owner's key must be rejected, got %v", err)
	}

	// 解封后恢复可用（避免误伤：吊销的是封禁态而非 Key 本身）
	if err := db.Exec(`UPDATE users SET banned_at = NULL WHERE id = ?`, owner).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, raw, "read"); err != nil {
		t.Fatalf("unbanned owner's key must work again: %v", err)
	}
}

// A7 配套：Key 所属账号行缺失时 fail-closed，不能默认放行。
func TestAuthenticateAPIKeyRejectsMissingOwner(t *testing.T) {
	svc, db, owner, projectID := newTestService(t)
	if err := db.Exec(`CREATE TABLE users (id BLOB PRIMARY KEY, banned_at DATETIME, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	raw, item, err := svc.IssueAPIKey(ctx, projectID, owner, "orphan", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if item.ID == uuid.Nil {
		t.Fatal("issued key must have an id")
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectID, raw, "read"); !errors.Is(err, ErrNoAccess) {
		t.Fatalf("key without a resolvable owner must be rejected, got %v", err)
	}
}

// 越权基线：用户 A 项目的 Key 不能用于访问用户 B 的项目。
func TestAuthenticateAPIKeyIsScopedToProject(t *testing.T) {
	svc, db, ownerA, projectA := newTestService(t)
	if err := db.Exec(`CREATE TABLE users (id BLOB PRIMARY KEY, banned_at DATETIME, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	ownerB := uuid.New()
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, ownerB).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	projectB, err := svc.CreateProject(ctx, ownerB, "Victim Project", "victim", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (id) VALUES (?)`, ownerA).Error; err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.IssueAPIKey(ctx, projectA, ownerA, "attacker", []string{"read"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIKey(ctx, projectB.ID, raw, "read"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("A 的 Key 在 B 项目必须无效，got %v", err)
	}
}
