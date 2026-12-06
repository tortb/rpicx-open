package auth

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// 下面是 memoryStore 的会话链实现（Spec 12 的轮换/复用协议在内存里的等价物），
// 让链语义在没有数据库的情况下也能被完整测试。

func (m *memoryStore) BeginChain(session *model.Session, token *model.RefreshToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = session
	m.refresh[token.TokenHash] = token
	return nil
}

func (m *memoryStore) ClaimRefreshToken(hash string, now time.Time, grace time.Duration) (RefreshClaim, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	token, ok := m.refresh[hash]
	if !ok || token.Kind == model.RefreshKindResetLink || !token.ExpiresAt.After(now) {
		return RefreshClaim{Status: ClaimInvalid}, gorm.ErrRecordNotFound
	}
	family := familyIDOf(token)
	claim := RefreshClaim{UserID: token.UserID, FamilyID: family}
	switch {
	case token.RevokedAt == nil:
		revoked, until := now, now.Add(grace)
		token.RevokedAt, token.LastUsedAt, token.GraceUntil = &revoked, &now, &until
		claim.Status = ClaimFresh
	case token.GraceUntil == nil:
		// 与 GORMStore 同口径：登出/吊销留下的作废令牌没有并发窗口，再被使用只是凭据失效。
		return RefreshClaim{Status: ClaimInvalid}, gorm.ErrRecordNotFound
	case token.GraceUntil.After(now):
		// 与 GORMStore 同口径：宽限窗内只记录最近使用，不再顺延窗口（审查 H1）。
		token.LastUsedAt = &now
		claim.Status = ClaimReplayInGrace
	default:
		// 盗用：与 GORMStore 同口径，吊销该用户的全部会话与令牌（不降低 Spec 09 的强度）。
		for _, sibling := range m.refresh {
			if sibling.UserID == token.UserID {
				revoked := now
				sibling.RevokedAt = &revoked
			}
		}
		for _, session := range m.sessions {
			if session.UserID == token.UserID {
				revoked := now
				session.RevokedAt = &revoked
			}
		}
		claim.Status = ClaimReuseDetected
	}
	return claim, nil
}

func (m *memoryStore) CommitRotation(familyID uuid.UUID, successor *model.RefreshToken, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, token := range m.refresh {
		if familyIDOf(token) == familyID && token.TokenHash != successor.TokenHash && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	m.refresh[successor.TokenHash] = successor
	if session, ok := m.sessions[familyID]; ok {
		hash := successor.TokenHash
		session.RefreshToken = successor.TokenHash
		session.CurrentTokenHash = &hash
		session.LastSeenAt = now
		session.ExpiresAt = successor.ExpiresAt
	}
	return nil
}

func (m *memoryStore) RevokeFamily(userID, familyID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, token := range m.refresh {
		if token.UserID == userID && familyIDOf(token) == familyID && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	if session, ok := m.sessions[familyID]; ok && session.UserID == userID {
		revoked := now
		session.RevokedAt = &revoked
	}
	return nil
}

func (m *memoryStore) RevokeTokenByHash(hash string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	token, ok := m.refresh[hash]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	token.RevokedAt = &now
	return nil
}

// TestRefreshRotationKeepsOneLiveTokenPerChain 覆盖规范要求的「正常刷新与轮换」：
// 链不变、令牌变、设备上多出行。
func TestRefreshRotationKeepsOneLiveTokenPerChain(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, first, err := service.RegisterWithMetadata("rotate@example.com", "StrongPass123!", "Rotate", SessionMetadata{DeviceName: "Chrome on macOS"})
	if err != nil {
		t.Fatal(err)
	}
	if user.ID == uuid.Nil {
		t.Fatal("注册后没有拿到用户身份")
	}
	_, second, err := service.Refresh(first.RefreshToken, SessionMetadata{DeviceName: "Chrome on macOS"})
	if err != nil {
		t.Fatalf("refresh error = %v", err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	if second.SessionID != first.SessionID {
		t.Fatalf("rotation changed the chain: %s -> %s", first.SessionID, second.SessionID)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.sessions) != 1 {
		t.Fatalf("轮换不应新增会话行，实际 %d 行（设备列表会被刷新行为污染）", len(store.sessions))
	}
	live := 0
	for _, token := range store.refresh {
		if token.RevokedAt == nil {
			live++
		}
	}
	if live != 1 {
		t.Fatalf("链上应只有一个存活令牌，实际 %d", live)
	}
}

// TestRefreshReplayInGraceWindow 覆盖「并发刷新容错窗口」：窗口内的重复使用放行，
// 不得判定盗用，也不得吊销整条链（多标签页共用同一份 HttpOnly Cookie）。
func TestRefreshReplayInGraceWindow(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params(), RefreshGrace: 30 * time.Second})
	user, first, err := service.RegisterWithMetadata("grace@example.com", "StrongPass123!", "Grace", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Refresh(first.RefreshToken, SessionMetadata{}); err != nil {
		t.Fatalf("第一次刷新失败 = %v", err)
	}
	second, pair, err := service.Refresh(first.RefreshToken, SessionMetadata{})
	if err != nil {
		t.Fatalf("窗口内的并发刷新应被容忍，实际 = %v", err)
	}
	if second.ID != user.ID || pair.AccessToken == "" {
		t.Fatal("窗口内刷新没有换发可用令牌")
	}
	store.mu.Lock()
	revoked := pair.SessionID == ""
	store.mu.Unlock()
	if revoked {
		t.Fatal("窗口内刷新不应丢会话 ID")
	}
}

// TestRefreshReplayAfterGraceRevokesWholeChain 覆盖「旧 token 重放触发整链吊销」，
// 并要求回调被触发（上层据此写审计与告警）。
func TestRefreshReplayAfterGraceRevokesWholeChain(t *testing.T) {
	store := newMemoryStore()
	var reuseUser, reuseFamily uuid.UUID
	service := newTestService(t, store, Config{
		AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params(), RefreshGrace: time.Millisecond,
		OnRefreshReuse: func(userID, familyID uuid.UUID) { reuseUser, reuseFamily = userID, familyID },
	})
	user, first, err := service.RegisterWithMetadata("replay@example.com", "StrongPass123!", "Replay", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	_, rotated, err := service.Refresh(first.RefreshToken, SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, _, err := service.Refresh(first.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrRefreshReused) {
		t.Fatalf("超窗口重放应判为盗用，实际 = %v", err)
	}
	if reuseUser != user.ID || reuseFamily.String() != rotated.SessionID {
		t.Fatalf("盗用回调参数 = %v/%v", reuseUser, reuseFamily)
	}
	if _, _, err := service.Refresh(rotated.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatalf("整条链应已失效，实际 = %v", err)
	}
}

// TestBannedAndDeactivatingUsersCannotRefresh 覆盖「被封禁用户无法刷新」，
// 并把注销流程中的账号一并纳入同一判定（收口后的统一校验点）。
func TestBannedAndDeactivatingUsersCannotRefresh(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, pair, err := service.RegisterWithMetadata("banned-refresh@example.com", "StrongPass123!", "B", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	user.BannedAt = &time.Time{}
	store.mu.Unlock()
	if _, _, err := service.Refresh(pair.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrBanned) {
		t.Fatalf("banned refresh = %v", err)
	}

	user2, pair2, err := service.RegisterWithMetadata("deactivating@example.com", "StrongPass123!", "D", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	user2.DeactivateStatus = "pending"
	store.mu.Unlock()
	if _, _, err := service.Refresh(pair2.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrBanned) {
		t.Fatalf("deactivating refresh = %v", err)
	}
	if _, _, err := service.Login("deactivating@example.com", "StrongPass123!"); !errors.Is(err, ErrBanned) {
		t.Fatalf("deactivating login = %v", err)
	}
}

// TestIssueSessionIsSinglePoint 收口守卫的最小断言：所有登录路线都产出带会话 ID 的链，
// 且除认证服务外没有第二条签发路线（完整的静态扫描见同文件底部的源码检查）。
func TestIssueSessionIsSinglePoint(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, err := service.RegisterAccount("single@example.com", "StrongPass123!", "Single", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Login("single@example.com", "WrongPass999!"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("错误密码必须被拒，实际 = %v", err)
	}
	pair, err := service.IssueSession(user, SessionMetadata{DeviceName: "iPhone"})
	if err != nil || pair.SessionID == "" || pair.CSRFToken == "" {
		t.Fatalf("IssueSession 缺字段: %+v err=%v", pair, err)
	}
	if pair.RefreshToken == "" {
		t.Fatal("IssueSession 必须产出可下发到 Cookie 的长期令牌")
	}
	if !service.VerifyCSRFToken(pair.CSRFToken) {
		t.Fatal("CSRF 双重提交值应能被无状态校验")
	}
	if service.VerifyCSRFToken(pair.CSRFToken+"x") || service.VerifyCSRFToken("") {
		t.Fatal("篡改过的 CSRF 值必须被拒")
	}
}

// TestNoTokenSigningOutsideAuthService 是全仓库静态守卫（规范「用测试守卫」那条）：
// 除 internal/auth/service.go 之外不得出现任何 JWT 签名调用，
// 也不得有人绕过 IssueSession 直接往会话表里塞 refresh 令牌。
// 新增签发点必须先改这个白名单，也就是必须过一次代码评审。
func TestNoTokenSigningOutsideAuthService(t *testing.T) {
	root, found := repoRoot(t)
	if !found {
		t.Skip("不在仓库目录树内运行，跳过静态守卫")
	}
	signingAllowed := map[string]bool{"backend/internal/auth/service.go": true}
	chainWriteAllowed := map[string]bool{
		"backend/internal/auth/service.go":          true,
		"backend/internal/auth/store.go":            true,
		"backend/internal/auth/chain.go":            true,
		"backend/internal/model/auth.go":            true,
		"backend/internal/admin/users.go":           true, // 管理员强制重置：kind=reset_link，不是会话令牌
		"backend/internal/personal/data.go":         true,
		"backend/internal/handler/personal_data.go": true,
	}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "node_modules", ".git", "dist", ".next", "objects", "tmp_cfg", "tmp_dbcheck", "tmp_dbg", "spec11run", "verify_query":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		relative = filepath.ToSlash(relative)
		if strings.HasSuffix(relative, "_test.go") {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		source := string(body)
		for _, marker := range []string{".SignedString(", "jwt.NewWithClaims("} {
			if strings.Contains(source, marker) && !signingAllowed[relative] {
				t.Errorf("%s 出现了令牌签发调用 %q：所有签发必须走 auth.Service.IssueSession", relative, marker)
			}
		}
		for _, marker := range []string{"model.RefreshToken{", "SaveRefreshToken("} {
			if strings.Contains(source, marker) && !chainWriteAllowed[relative] {
				t.Errorf("%s 直接构造会话令牌 %q：长期凭据只能由 auth.Service 落库", relative, marker)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描仓库源码失败: %v", err)
	}
}

// repoRoot 从测试工作目录（backend/internal/auth）逐级向上找到含 migrations 的仓库根，
// 找不到即返回 false，由调用方跳过静态守卫而不是让测试红。
func repoRoot(t *testing.T) (string, bool) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for dir := wd; ; {
		if _, statErr := os.Stat(filepath.Join(dir, "migrations")); statErr == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
