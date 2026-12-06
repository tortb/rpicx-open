package auth

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

func TestMFASetupStoresEncryptedSecret(t *testing.T) {
	store := newMemoryStore()
	key, err := security.NewEncrypter(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewMFAService(store, key)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	setup, err := service.BeginSetup(userID, "user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	factor := store.mfa[userID]
	if factor == nil || factor.TOTPSecret == setup.Secret || bytes.Contains([]byte(factor.TOTPSecret), []byte(setup.Secret)) {
		t.Fatalf("secret leaked: stored=%q", factor.TOTPSecret)
	}
	_ = model.MFAFactor{}
}
