package security

import (
	"encoding/json"
	"errors"
)

func EncryptCredentials(encrypter *Encrypter, configID string, credentials map[string]string) ([]byte, error) {
	if encrypter == nil {
		return nil, errors.New("encrypter is required")
	}
	plaintext, err := json.Marshal(credentials)
	if err != nil {
		return nil, err
	}
	envelope, err := encrypter.Encrypt(plaintext, "storage-config:"+configID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

func DecryptCredentials(encrypter *Encrypter, configID string, stored []byte) (map[string]string, error) {
	if encrypter == nil {
		return nil, errors.New("encrypter is required")
	}
	var envelope Envelope
	if err := json.Unmarshal(stored, &envelope); err != nil {
		return nil, errors.New("invalid encrypted credentials")
	}
	plaintext, err := encrypter.Decrypt(envelope, "storage-config:"+configID)
	if err != nil {
		return nil, err
	}
	var credentials map[string]string
	if err := json.Unmarshal(plaintext, &credentials); err != nil {
		return nil, err
	}
	return credentials, nil
}
