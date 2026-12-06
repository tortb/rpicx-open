package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// TestRequireJWTWithUserStoreChecksSessionLivenessOnPostgres 钉住会话存活校验（Spec 12 §2.5）
// 在真实 Postgres 上的行为：正常会话必须放行、已吊销会话必须拒绝。
// 内存/sqlite 都覆盖不到这一条——把 revoked_at 扫进 *time.Time 时，
// NULL 会让 database/sql 报 Scan error，结果所有在线会话被判成已吊销、全站 401。
func TestRequireJWTWithUserStoreChecksSessionLivenessOnPostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	key := testRSAKey(t)

	userID := uuid.New()
	sessionID := uuid.New()
	rawHash := make([]byte, 32)
	if _, err := rand.Read(rawHash); err != nil {
		t.Fatal(err)
	}
	tokenHash := hex.EncodeToString(rawHash)

	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM sessions WHERE id = $1", sessionID).Error
		_ = db.Exec("DELETE FROM users WHERE id = $1", userID).Error
	})

	user := model.User{
		ID: userID, Email: fmt.Sprintf("spec12-mw-it-%d@invalid.test", time.Now().UnixNano()),
		Nickname: "spec12-mw-it", PasswordHash: "not-a-real-hash",
		// inet 列不接受空串，测试数据必须给合法 IP。
		RegisterIP: "127.0.0.1", LastLoginIP: "127.0.0.1",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("插入测试用户失败: %v", err)
	}
	session := model.Session{
		ID:               sessionID,
		UserID:           userID,
		RefreshToken:     tokenHash,
		CurrentTokenHash: &tokenHash,
		DeviceName:       "spec12-mw-it",
		IPAddress:        "127.0.0.1",
		LastSeenAt:       time.Now(),
		ExpiresAt:        time.Now().Add(time.Hour),
	}
	if err := db.Create(&session).Error; err != nil {
		t.Fatalf("插入测试会话失败: %v", err)
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": userID.String(), "type": "access", "iss": "test", "ver": user.TokenVersion,
		"sid": sessionID.String(), "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	handler := RequireJWTWithKeyAndUserStore(&key.PublicKey, "test", db, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func() int {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Authorization", "Bearer "+signed)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}

	if code := call(); code != http.StatusNoContent {
		t.Fatalf("存活会话被拒绝: status=%d（revoked_at 为 NULL 时不得判成已吊销）", code)
	}
	if err := db.Model(&model.Session{}).Where("id = ?", sessionID).Update("revoked_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if code := call(); code != http.StatusUnauthorized {
		t.Fatalf("已吊销会话仍可用: status=%d", code)
	}
}
