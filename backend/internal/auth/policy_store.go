package auth

import (
	"errors"

	"github.com/google/uuid"
)

type Admin2FAStore struct{ store UserStore }

func NewAdmin2FAStore(store UserStore) *Admin2FAStore { return &Admin2FAStore{store: store} }
func (s *Admin2FAStore) Role(userID uuid.UUID) (string, error) {
	user, err := s.store.FindUserByID(userID)
	if err != nil {
		return "", err
	}
	return user.Role, nil
}
func (s *Admin2FAStore) Enabled(userID uuid.UUID) (bool, error) {
	mfaStore, ok := s.store.(MFAStore)
	if !ok {
		return false, errors.New("MFA store unavailable")
	}
	factor, err := mfaStore.FindMFA(userID)
	return err == nil && factor.Enabled, nil
}
