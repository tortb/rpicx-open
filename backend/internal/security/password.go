package security

import (
	"errors"
	"strings"
	"unicode"
)

var ErrWeakPassword = errors.New("password does not meet security requirements")

var commonPasswords = map[string]struct{}{
	"password": {}, "password123": {}, "password1234": {}, "qwerty123": {},
	"12345678": {}, "123456789": {}, "1234567890": {}, "letmein123": {},
	"admin123": {}, "iloveyou": {},
}

func ValidatePassword(password string) error {
	if len([]rune(password)) < 10 || len(password) > 256 {
		return ErrWeakPassword
	}
	if _, exists := commonPasswords[strings.ToLower(password)]; exists {
		return ErrWeakPassword
	}
	var upper, lower, digit, symbol bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			symbol = true
		}
	}
	if !upper || !lower || !digit || !symbol {
		return ErrWeakPassword
	}
	return nil
}
