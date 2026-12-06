package auth

import (
	"errors"
	"testing"
	"time"
)

func TestRefreshReuseRevokesAllSessions(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params(), RefreshGrace: time.Millisecond})
	user, first, err := service.RegisterWithMetadata("session@example.com", "StrongPass123!", "Session", SessionMetadata{DeviceName: "Mac", IPAddress: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.sessions) != 1 {
		t.Fatalf("sessions=%d", len(store.sessions))
	}
	_, second, err := service.LoginWithMetadata("session@example.com", "StrongPass123!", SessionMetadata{DeviceName: "iPhone", IPAddress: "127.0.0.2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.sessions) != 2 {
		t.Fatalf("sessions=%d", len(store.sessions))
	}
	if _, _, err := service.Refresh(first.RefreshToken, SessionMetadata{}); err != nil {
		t.Fatal(err)
	}
	// 超出并发容错窗口后的重放才是盗用（窗口内的重复请求属于多标签页竞争，见 spec12_chain_test.go）。
	time.Sleep(20 * time.Millisecond)
	if _, _, err := service.Refresh(first.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrRefreshReused) {
		t.Fatalf("expected refresh reuse detection, got %v", err)
	}
	for _, session := range store.sessions {
		if session.UserID == user.ID && session.RevokedAt == nil {
			t.Fatal("session remained active after refresh reuse")
		}
	}
	_ = second
}
