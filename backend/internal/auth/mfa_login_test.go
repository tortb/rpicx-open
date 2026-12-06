package auth

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

func TestEnabledMFABlocksLoginUntilVerified(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, _, err := service.RegisterWithMetadata("mfa-login@example.com", "StrongPass123!", "MFA", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	secret := "JBSWY3DPEHPK3PXP"
	recoveryHash, err := security.HashRecoveryCode("RECOVERY123")
	if err != nil {
		t.Fatal(err)
	}
	hashes, _ := json.Marshal([]string{recoveryHash})
	store.mfa[user.ID] = &model.MFAFactor{UserID: user.ID, TOTPSecret: secret, RecoveryHashes: hashes, Enabled: true}
	_, _, err = service.Login("mfa-login@example.com", "StrongPass123!")
	if err != ErrMFARequired {
		t.Fatalf("err=%v", err)
	}
	code, _ := security.TOTPCode(secret, time.Now())
	verified, pair, err := service.VerifyMFAAndIssue(user.ID, code, SessionMetadata{DeviceName: "test"})
	if err != nil || verified.ID != user.ID || pair.AccessToken == "" {
		t.Fatalf("verified=%v pair=%v err=%v", verified, pair, err)
	}
}

func TestEncryptedMFACanIssueTokens(t *testing.T) {
	store := newMemoryStore()
	encrypter, err := security.NewEncrypter(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params(), MFAEncrypter: encrypter})
	user, _, err := service.RegisterWithMetadata("encrypted-mfa@example.com", "StrongPass123!", "MFA", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	secret := "JBSWY3DPEHPK3PXP"
	storedSecret, err := encrypter.EncryptString(secret, "mfa:"+user.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	store.mfa[user.ID] = &model.MFAFactor{UserID: user.ID, TOTPSecret: storedSecret, Enabled: true}
	code, err := security.TOTPCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, pair, err := service.VerifyMFAAndIssue(user.ID, code, SessionMetadata{DeviceName: "test"})
	if err != nil || verified.ID != user.ID || pair.AccessToken == "" {
		t.Fatalf("verified=%v pair=%v err=%v", verified, pair, err)
	}
}
