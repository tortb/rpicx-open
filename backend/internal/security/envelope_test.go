package security

import (
	"bytes"
	"testing"
)

func TestEnvelopeEncryptDecryptAndAAD(t *testing.T) {
	encrypter, err := NewEncrypter(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := encrypter.Encrypt([]byte("secret-value"), "storage-config:1")
	if err != nil {
		t.Fatal(err)
	}
	if string(envelope.Ciphertext) == "secret-value" {
		t.Fatal("plaintext leaked")
	}
	plain, err := encrypter.Decrypt(envelope, "storage-config:1")
	if err != nil || string(plain) != "secret-value" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
	if _, err := encrypter.Decrypt(envelope, "storage-config:2"); err == nil {
		t.Fatal("AAD mismatch should fail")
	}
}
func TestEnvelopeRejectsInvalidMasterKey(t *testing.T) {
	if _, err := NewEncrypter([]byte("short")); err != ErrInvalidMasterKey {
		t.Fatalf("err=%v", err)
	}
}
func TestRedactSecret(t *testing.T) {
	if got := RedactSecret("AKIA123456789XYZ"); got != "AKIA****9XYZ" {
		t.Fatalf("got=%q", got)
	}
	if got := RedactSecret("short"); got != "*****" {
		t.Fatalf("got=%q", got)
	}
}
