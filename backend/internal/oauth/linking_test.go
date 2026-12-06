package oauth

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

type linkStore struct {
	identityUser uuid.UUID
	emailUser    uuid.UUID
	count        int
	password     bool
}

func (s linkStore) FindIdentity(string, string) (uuid.UUID, error) {
	if s.identityUser != uuid.Nil {
		return s.identityUser, nil
	}
	return uuid.Nil, errors.New("not found")
}
func (s linkStore) FindUserByEmail(string) (uuid.UUID, error) {
	if s.emailUser != uuid.Nil {
		return s.emailUser, nil
	}
	return uuid.Nil, errors.New("not found")
}
func (s *linkStore) CreateIdentity(uuid.UUID, ExternalIdentity) error          { s.count++; return nil }
func (s linkStore) CountIdentities(uuid.UUID) (int, error)                     { return s.count, nil }
func (s linkStore) HasPassword(uuid.UUID) (bool, error)                        { return s.password, nil }
func (s linkStore) ListIdentities(uuid.UUID) ([]model.ExternalIdentity, error) { return nil, nil }
func (s *linkStore) DeleteIdentity(uuid.UUID, string, string) error            { s.count--; return nil }
func TestLinkRequiresConfirmationForExistingEmail(t *testing.T) {
	store := &linkStore{emailUser: uuid.New()}
	_, err := LinkExternalIdentity(store, ExternalIdentity{Provider: "github", ProviderID: "1", Email: "user@example.com"}, false)
	if !errors.Is(err, ErrEmailConflict) {
		t.Fatalf("err=%v", err)
	}
}
func TestUnlinkKeepsOneLoginMethod(t *testing.T) {
	store := &linkStore{count: 1, password: false}
	if err := UnlinkExternalIdentity(store, uuid.New(), "github", "1"); !errors.Is(err, ErrLastLoginMethod) {
		t.Fatalf("err=%v", err)
	}
}
