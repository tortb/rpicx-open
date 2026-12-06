package security

import (
	"bytes"
	"testing"
)

func TestCredentialHelpers(t *testing.T) {
	encrypter, err := NewEncrypter(bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := EncryptCredentials(encrypter, "abc", map[string]string{"secret": "value", "access_key": "AKIA"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("value")) {
		t.Fatal("credential leaked")
	}
	credentials, err := DecryptCredentials(encrypter, "abc", stored)
	if err != nil || credentials["secret"] != "value" {
		t.Fatalf("credentials=%v err=%v", credentials, err)
	}
}
