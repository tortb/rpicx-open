package security

import (
	"errors"
	"sync"
)

var ErrNoKeyMatched = errors.New("no encryption key matched")

type Keyring struct {
	mu       sync.RWMutex
	current  *Encrypter
	previous *Encrypter
}

func NewKeyring(current *Encrypter, previous ...*Encrypter) (*Keyring, error) {
	if current == nil {
		return nil, errors.New("current encrypter is required")
	}
	var old *Encrypter
	if len(previous) > 0 {
		old = previous[0]
	}
	return &Keyring{current: current, previous: old}, nil
}
func (k *Keyring) Encrypt(plaintext []byte, aad string) (Envelope, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.current.Encrypt(plaintext, aad)
}
func (k *Keyring) Decrypt(envelope Envelope, aad string) ([]byte, bool, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	plain, err := k.current.Decrypt(envelope, aad)
	if err == nil {
		return plain, false, nil
	}
	if k.previous != nil {
		plain, oldErr := k.previous.Decrypt(envelope, aad)
		if oldErr == nil {
			return plain, true, nil
		}
	}
	return nil, false, ErrNoKeyMatched
}
func (k *Keyring) Rotate(current, previous *Encrypter) error {
	if current == nil {
		return errors.New("current encrypter is required")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.previous = previous
	k.current = current
	return nil
}
