package oauth

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidChallenge = errors.New("invalid MFA challenge")

type MFAChallengeStore interface {
	SaveChallenge(challenge string, userID uuid.UUID, ttl time.Duration) error
	ConsumeChallenge(challenge string) (uuid.UUID, error)
}

func NewMFAChallenge() (string, error) { return randomString(32) }
func ValidateChallenge(challenge string) error {
	if strings.TrimSpace(challenge) == "" {
		return ErrInvalidChallenge
	}
	return nil
}
