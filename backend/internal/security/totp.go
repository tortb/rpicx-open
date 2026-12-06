package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidTOTP = errors.New("invalid TOTP code")

func GenerateTOTPSecret() (string, error) {
	data := make([]byte, 20)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(data), "="), nil
}

func TOTPCode(secret string, at time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil || len(key) == 0 {
		return "", ErrInvalidTOTP
	}
	counter := uint64(at.Unix() / 30)
	message := []byte{byte(counter >> 56), byte(counter >> 48), byte(counter >> 40), byte(counter >> 32), byte(counter >> 24), byte(counter >> 16), byte(counter >> 8), byte(counter)}
	hash := hmac.New(sha1.New, key)
	_, _ = hash.Write(message)
	digest := hash.Sum(nil)
	offset := digest[len(digest)-1] & 0x0f
	value := (uint32(digest[offset])&0x7f)<<24 | uint32(digest[offset+1])<<16 | uint32(digest[offset+2])<<8 | uint32(digest[offset+3])
	return fmt.Sprintf("%06d", value%1000000), nil
}

func VerifyTOTP(secret, code string, at time.Time) bool {
	_, ok := VerifyTOTPStep(secret, code, at)
	return ok
}

// VerifyTOTPStep 与 VerifyTOTP 判定相同，但额外返回命中的时间步
// （Unix 时间 / 30s），供上层做「同一验证码只允许使用一次」的重放抑制。
func VerifyTOTPStep(secret, code string, at time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	for delta := -1; delta <= 1; delta++ {
		candidate := at.Add(time.Duration(delta) * 30 * time.Second)
		expected, err := TOTPCode(secret, candidate)
		if err == nil && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return candidate.Unix() / 30, true
		}
	}
	return 0, false
}

func GenerateRecoveryCodes(count int) ([]string, error) {
	if count <= 0 {
		count = 10
	}
	codes := make([]string, count)
	for i := range codes {
		// 16 字节（128 bit）CSPRNG 熵，避免恢复码被枚举/暴力破解。
		data := make([]byte, 16)
		if _, err := rand.Read(data); err != nil {
			return nil, err
		}
		codes[i] = strings.ToUpper(hex.EncodeToString(data))
	}
	return codes, nil
}

// HashRecoveryCode 使用 Argon2id（加盐慢哈希）生成恢复码摘要，避免高熵恢复码被离线爆破。
func HashRecoveryCode(code string) (string, error) {
	return HashPassword(normalizeRecoveryCode(code))
}

// VerifyRecoveryCode 校验恢复码：优先按 Argon2id 校验，兼容历史 SHA1 摘要（重新生成后自动升级）。
func VerifyRecoveryCode(code, hash string) bool {
	if strings.HasPrefix(hash, "$argon2id$") {
		ok, err := VerifyPassword(hash, normalizeRecoveryCode(code))
		return err == nil && ok
	}
	legacy := hex.EncodeToString(legacyRecoveryHash(code))
	return subtle.ConstantTimeCompare([]byte(legacy), []byte(hash)) == 1
}

func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func legacyRecoveryHash(value string) []byte {
	sum := sha1.Sum([]byte(normalizeRecoveryCode(value) + ":rpicx-recovery"))
	return sum[:]
}
func OTPAuthURI(secret, email, issuer string) string {
	return "otpauth://totp/" + issuer + ":" + email + "?secret=" + secret + "&issuer=" + issuer + "&algorithm=SHA1&digits=6&period=30"
}
func ParseOTPCode(value string) (int, error) { return strconv.Atoi(strings.TrimSpace(value)) }
