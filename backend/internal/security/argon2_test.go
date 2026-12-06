package security

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("CorrectHorse!123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("hash prefix = %q", hash)
	}
	ok, err := VerifyPassword(hash, "CorrectHorse!123")
	if err != nil || !ok {
		t.Fatalf("verify = %v, err = %v", ok, err)
	}
	ok, err = VerifyPassword(hash, "WrongPass123!")
	if err != nil || ok {
		t.Fatalf("wrong password verify = %v, err = %v", ok, err)
	}
}

func TestVerifyPasswordAcceptsLegacyBcrypt(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("CorrectHorse!123"), 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(string(hash), "CorrectHorse!123")
	if err != nil || !ok {
		t.Fatalf("bcrypt verify = %v, err = %v", ok, err)
	}
	ok, err = VerifyPassword(string(hash), "WrongPass123!")
	if err != nil || ok {
		t.Fatalf("wrong password bcrypt verify = %v, err = %v", ok, err)
	}
}

func TestHashPasswordWithParamsRoundTrip(t *testing.T) {
	params := Argon2Params{Memory: 4096, Time: 2, Threads: 1, KeyLen: 32}
	hash, err := HashPasswordWith("RoundTripPass!42", params)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(hash, "RoundTripPass!42")
	if err != nil || !ok {
		t.Fatalf("verify = %v, err = %v", ok, err)
	}
}

func TestVerifyPasswordRejectsTamperedHash(t *testing.T) {
	hash, err := HashPassword("TamperMe!123")
	if err != nil {
		t.Fatal(err)
	}
	tampered := hash[:len(hash)-2] + "00"
	ok, err := VerifyPassword(tampered, "TamperMe!123")
	if ok {
		t.Fatalf("tampered hash verified successfully (err=%v)", err)
	}
}
