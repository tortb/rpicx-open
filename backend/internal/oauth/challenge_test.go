package oauth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryChallengeStore struct{ values map[string]uuid.UUID }

func (s *memoryChallengeStore) SaveChallenge(challenge string, userID uuid.UUID, _ time.Duration) error {
	if s.values == nil {
		s.values = map[string]uuid.UUID{}
	}
	s.values[challenge] = userID
	return nil
}
func (s *memoryChallengeStore) ConsumeChallenge(challenge string) (uuid.UUID, error) {
	userID, ok := s.values[challenge]
	if !ok {
		return uuid.Nil, ErrInvalidChallenge
	}
	delete(s.values, challenge)
	return userID, nil
}
func TestMFAChallengeIsOneTime(t *testing.T) {
	store := &memoryChallengeStore{}
	userID := uuid.New()
	if err := store.SaveChallenge("challenge", userID, time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := store.ConsumeChallenge("challenge")
	if err != nil || got != userID {
		t.Fatalf("got=%s err=%v", got, err)
	}
	if _, err := store.ConsumeChallenge("challenge"); err != ErrInvalidChallenge {
		t.Fatalf("replay err=%v", err)
	}
}
