package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var ErrInvalidMasterKey = errors.New("master key must be exactly 32 bytes")

type Envelope struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type Encrypter struct{ key []byte }

func NewEncrypter(masterKey []byte) (*Encrypter, error) {
	if len(masterKey) != 32 {
		return nil, ErrInvalidMasterKey
	}
	key := append([]byte(nil), masterKey...)
	return &Encrypter{key: key}, nil
}

func (e *Encrypter) Encrypt(plaintext []byte, associatedData string) (Envelope, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return Envelope{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Envelope{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return Envelope{}, err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(associatedData))
	return Envelope{Version: 1, Algorithm: "AES-256-GCM", Nonce: base64.RawStdEncoding.EncodeToString(nonce), Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext)}, nil
}

func (e *Encrypter) Decrypt(envelope Envelope, associatedData string) ([]byte, error) {
	if envelope.Version != 1 || envelope.Algorithm != "AES-256-GCM" {
		return nil, errors.New("unsupported envelope")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(envelope.Nonce)
	if err != nil {
		return nil, errors.New("invalid envelope nonce")
	}
	ciphertext, err := base64.RawStdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return nil, errors.New("invalid envelope ciphertext")
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(associatedData))
	if err != nil {
		return nil, errors.New("envelope authentication failed")
	}
	return plaintext, nil
}

func (e *Encrypter) EncryptString(value, associatedData string) (string, error) {
	envelope, err := e.Encrypt([]byte(value), associatedData)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(envelope)
	return string(data), err
}
func (e *Encrypter) DecryptString(value, associatedData string) (string, error) {
	var envelope Envelope
	if err := json.Unmarshal([]byte(value), &envelope); err != nil {
		return "", errors.New("invalid envelope JSON")
	}
	plaintext, err := e.Decrypt(envelope, associatedData)
	return string(plaintext), err
}

func RedactSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 8 {
		return strings.Repeat("*", len(value))
	}
	return fmt.Sprintf("%s****%s", value[:4], value[len(value)-4:])
}
