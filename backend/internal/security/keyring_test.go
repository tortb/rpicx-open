package security

import (
	"bytes"
	"testing"
)

func TestKeyringDecryptsPreviousAndMarksForReencrypt(t *testing.T) {
	oldKey, _ := NewEncrypter(bytes.Repeat([]byte{1}, 32))
	newKey, _ := NewEncrypter(bytes.Repeat([]byte{2}, 32))
	oldEnvelope, _ := oldKey.Encrypt([]byte("secret"), "aad")
	keyring, _ := NewKeyring(newKey, oldKey)
	plain, shouldReencrypt, err := keyring.Decrypt(oldEnvelope, "aad")
	if err != nil || !shouldReencrypt || string(plain) != "secret" {
		t.Fatalf("plain=%q reencrypt=%v err=%v", plain, shouldReencrypt, err)
	}
	currentEnvelope, _ := keyring.Encrypt([]byte("secret"), "aad")
	if _, err := newKey.Decrypt(currentEnvelope, "aad"); err != nil {
		t.Fatal(err)
	}
}
