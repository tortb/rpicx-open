package security

import (
	"errors"
	"testing"
)

func TestValidatePasswordRejectsWeakPasswords(t *testing.T) {
	for _, password := range []string{"short", "password123", "alllowercase123!", "ALLUPPERCASE123!", "NoSymbol12345"} {
		if !errors.Is(ValidatePassword(password), ErrWeakPassword) {
			t.Fatalf("password %q should be rejected", password)
		}
	}
}

func TestValidatePasswordAcceptsStrongPassword(t *testing.T) {
	if err := ValidatePassword("StrongPass123!"); err != nil {
		t.Fatal(err)
	}
}
