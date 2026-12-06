package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/model"
)

// handlerStore 的会话链实现（Spec 12）。测试替身与 auth 包内的 memoryStore 同口径：
// 轮换原地更新会话行、窗口内放行、超窗口判盗用并吊销该用户全部会话。
func (s *handlerStore) BeginChain(session *model.Session, token *model.RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions == nil {
		s.sessions = map[uuid.UUID]*model.Session{}
	}
	s.sessions[session.ID] = session
	s.refresh[token.TokenHash] = token
	return nil
}

func (s *handlerStore) ClaimRefreshToken(hash string, now time.Time, grace time.Duration) (auth.RefreshClaim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.refresh[hash]
	if !ok || token.Kind == model.RefreshKindResetLink || !token.ExpiresAt.After(now) {
		return auth.RefreshClaim{Status: auth.ClaimInvalid}, gorm.ErrRecordNotFound
	}
	claim := auth.RefreshClaim{UserID: token.UserID}
	if token.FamilyID != nil {
		claim.FamilyID = *token.FamilyID
	}
	switch {
	case token.RevokedAt == nil:
		revoked, until := now, now.Add(grace)
		token.RevokedAt, token.LastUsedAt, token.GraceUntil = &revoked, &now, &until
		claim.Status = auth.ClaimFresh
	case token.GraceUntil == nil:
		return auth.RefreshClaim{Status: auth.ClaimInvalid}, gorm.ErrRecordNotFound
	case token.GraceUntil.After(now):
		// 与 GORMStore 同口径：宽限窗内只记录最近使用，不再顺延窗口（审查 H1）。
		token.LastUsedAt = &now
		claim.Status = auth.ClaimReplayInGrace
	default:
		for _, sibling := range s.refresh {
			if sibling.UserID == token.UserID {
				revoked := now
				sibling.RevokedAt = &revoked
			}
		}
		claim.Status = auth.ClaimReuseDetected
	}
	return claim, nil
}

func (s *handlerStore) CommitRotation(familyID uuid.UUID, successor *model.RefreshToken, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.refresh {
		if token.FamilyID != nil && *token.FamilyID == familyID && token.TokenHash != successor.TokenHash && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	s.refresh[successor.TokenHash] = successor
	if session, ok := s.sessions[familyID]; ok {
		hash := successor.TokenHash
		session.RefreshToken = successor.TokenHash
		session.CurrentTokenHash = &hash
		session.LastSeenAt = now
		session.ExpiresAt = successor.ExpiresAt
	}
	return nil
}

func (s *handlerStore) RevokeFamily(userID, familyID uuid.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.refresh {
		if token.UserID == userID && token.FamilyID != nil && *token.FamilyID == familyID && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	if session, ok := s.sessions[familyID]; ok && session.UserID == userID {
		revoked := now
		session.RevokedAt = &revoked
	}
	return nil
}

func (s *handlerStore) FindRefreshToken(hash string) (*model.RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.refresh[hash]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return token, nil
}

func (s *handlerStore) RevokeTokenByHash(hash string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.refresh[hash]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	token.RevokedAt = &now
	return nil
}

// RevokeSession 吊销单条会话链（一台设备）。刻意不递增 token_version：
// 单设备登出不应波及其他设备的 Access Token（Spec 12 §2.5）。
func (s *handlerStore) RevokeSession(userID, sessionID uuid.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok || session.UserID != userID {
		return gorm.ErrRecordNotFound
	}
	revoked := now
	session.RevokedAt = &revoked
	for _, token := range s.refresh {
		if token.FamilyID != nil && *token.FamilyID == sessionID && token.RevokedAt == nil {
			cutoff := now
			token.RevokedAt = &cutoff
		}
	}
	return nil
}

// RevokeAllSessions 吊销该用户全部会话（全局登出/改密/封禁/盗用判定）。
func (s *handlerStore) RevokeAllSessions(userID uuid.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range s.sessions {
		if session.UserID == userID && session.RevokedAt == nil {
			revoked := now
			session.RevokedAt = &revoked
		}
	}
	for _, token := range s.refresh {
		if token.UserID == userID && token.RevokedAt == nil {
			revoked := now
			token.RevokedAt = &revoked
		}
	}
	return nil
}

func (s *handlerStore) ListSessions(userID uuid.UUID, now time.Time) ([]model.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []model.Session{}
	for _, session := range s.sessions {
		if session.UserID == userID && session.RevokedAt == nil && session.ExpiresAt.After(now) {
			items = append(items, *session)
		}
	}
	return items, nil
}

func (s *handlerStore) RevokeOtherSessions(userID, currentSessionID uuid.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, session := range s.sessions {
		if session.UserID == userID && id != currentSessionID && session.RevokedAt == nil {
			revoked := now
			session.RevokedAt = &revoked
		}
	}
	return nil
}

func postJSONWithCookies(t *testing.T, handler http.HandlerFunc, body interface{}, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler(recorder, req)
	return recorder
}

// TestSessionAndRefreshCookiesAreHttpOnly —— Spec 12 要求 refresh token 只能出现在
// HttpOnly Cookie 里：登录响应体不含它，Set-Cookie 带全部属性且不带 Domain。
func TestSessionAndRefreshCookiesAreHttpOnly(t *testing.T) {
	handler := newAuthHandler(t)
	credentials := map[string]string{"email": "cookie@example.com", "password": "StrongPass123!"}
	if register := postJSON(t, handler.Register, credentials); register.Code != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", register.Code, register.Body.String())
	}

	login := postJSON(t, handler.Login, credentials)
	if login.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", login.Code, login.Body.String())
	}
	if bytes.Contains(login.Body.Bytes(), []byte("refresh_token")) {
		t.Fatalf("长期凭据不得出现在响应体里：%s", login.Body.String())
	}

	var hasRefresh, hasCSRF bool
	for _, cookie := range login.Result().Cookies() {
		switch cookie.Name {
		case auth.RefreshCookieNamePlain, auth.RefreshCookieName:
			hasRefresh = true
			if !cookie.HttpOnly {
				t.Errorf("refresh Cookie %q 必须是 HttpOnly", cookie.Name)
			}
			if cookie.Domain != "" {
				t.Errorf("refresh Cookie 不得设 Domain（host-only），实际 %q", cookie.Domain)
			}
			if cookie.Path != "/" {
				t.Errorf("refresh Cookie Path = %q", cookie.Path)
			}
			if cookie.SameSite != http.SameSiteStrictMode {
				t.Errorf("refresh Cookie SameSite = %v，默认应为 Strict", cookie.SameSite)
			}
		case auth.CSRFCookieNamePlain, auth.CSRFCookieName:
			hasCSRF = true
			if cookie.HttpOnly {
				t.Error("CSRF 双重提交值必须可被前端读取（非 HttpOnly）")
			}
		}
	}
	if !hasRefresh || !hasCSRF {
		t.Fatalf("登录应下发 refresh 与 csrf 两条 Cookie，实际 refresh=%v csrf=%v", hasRefresh, hasCSRF)
	}
}

// TestRefreshRequiresCookieNotBody —— 刷新端点只认 Cookie，请求体里的旧式令牌不再被接受。
func TestRefreshRequiresCookieNotBody(t *testing.T) {
	handler := newAuthHandler(t)
	credentials := map[string]string{"email": "refresh-cookie@example.com", "password": "StrongPass123!"}
	postJSON(t, handler.Register, credentials)
	login := postJSON(t, handler.Login, credentials)

	stale := postJSON(t, handler.Refresh, map[string]string{"refresh_token": "whatever"})
	if stale.Code != http.StatusUnauthorized {
		t.Fatalf("无 Cookie 的刷新必须 401，实际 %d", stale.Code)
	}

	refreshed := postJSONWithCookies(t, handler.Refresh, map[string]string{}, login.Result().Cookies())
	if refreshed.Code != http.StatusOK {
		t.Fatalf("带 Cookie 的刷新应成功，实际 %d body=%s", refreshed.Code, refreshed.Body.String())
	}
	if bytes.Contains(refreshed.Body.Bytes(), []byte("refresh_token")) {
		t.Fatalf("刷新响应体也不得带长期凭据：%s", refreshed.Body.String())
	}
}

// TestLogoutClearsCookiesAndRevokes —— 登出必须服务端吊销并清 Cookie，且不要求 Bearer。
func TestLogoutClearsCookiesAndRevokes(t *testing.T) {
	handler := newAuthHandler(t)
	credentials := map[string]string{"email": "logout-cookie@example.com", "password": "StrongPass123!"}
	postJSON(t, handler.Register, credentials)
	login := postJSON(t, handler.Login, credentials)
	sessionCookies := login.Result().Cookies()

	logout := postJSONWithCookies(t, handler.Logout, map[string]string{}, sessionCookies)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d body=%s", logout.Code, logout.Body.String())
	}
	cleared := 0
	for _, cookie := range logout.Result().Cookies() {
		if cookie.MaxAge < 0 {
			cleared++
		}
	}
	if cleared != 4 {
		t.Fatalf("登出应清 4 条 Cookie（带/不带前缀各两种），实际 %d", cleared)
	}
	after := postJSONWithCookies(t, handler.Refresh, map[string]string{}, sessionCookies)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("登出后旧 Cookie 不得再换发令牌，实际 %d", after.Code)
	}
}

// TestLegacyMigrateIssuesCookies —— 平滑迁移：旧 localStorage 令牌一次性换取成 Cookie 会话。
func TestLegacyMigrateIssuesCookies(t *testing.T) {
	handler := newAuthHandler(t)
	credentials := map[string]string{"email": "legacy@example.com", "password": "StrongPass123!"}
	postJSON(t, handler.Register, credentials)
	postJSON(t, handler.Login, credentials)

	// 模拟迁移前的存量令牌：用户在旧客户端上已经拿到的长期凭据。
	user, err := handler.service.FindUserByEmail("legacy@example.com")
	if err != nil {
		t.Fatal(err)
	}
	legacyPair, err := handler.service.IssueSession(user, auth.SessionMetadata{DeviceName: "old-client"})
	if err != nil {
		t.Fatal(err)
	}

	migrate := postJSON(t, handler.LegacyMigrate, map[string]string{"refresh_token": legacyPair.RefreshToken})
	if migrate.Code != http.StatusOK {
		t.Fatalf("迁移应成功，实际 %d body=%s", migrate.Code, migrate.Body.String())
	}
	again := postJSON(t, handler.LegacyMigrate, map[string]string{"refresh_token": legacyPair.RefreshToken})
	if again.Code != http.StatusUnauthorized {
		t.Fatalf("旧令牌换取后必须立刻作废，实际 %d", again.Code)
	}
}
