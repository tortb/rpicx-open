package security

import (
	"encoding/hex"
	"testing"
	"time"
)

func TestTOTPVerifyWithClockSkew(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	at := time.Unix(1700000000, 0)
	code, err := TOTPCode(secret, at)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyTOTP(secret, code, at) || !VerifyTOTP(secret, code, at.Add(30*time.Second)) {
		t.Fatalf("code=%s", code)
	}
	if VerifyTOTP(secret, "000000", at) {
		t.Fatal("invalid code accepted")
	}
}
func TestRecoveryCodesAreHashedAndOneValueVerifies(t *testing.T) {
	codes, err := GenerateRecoveryCodes(10)
	if err != nil || len(codes) != 10 {
		t.Fatalf("codes=%v err=%v", codes, err)
	}
	hash, err := HashRecoveryCode(codes[0])
	if err != nil {
		t.Fatal(err)
	}
	if VerifyRecoveryCode(codes[1], hash) || !VerifyRecoveryCode(codes[0], hash) {
		t.Fatal("recovery code verification failed")
	}
	// 高熵：16 字节 → 32 个十六进制字符。
	if len(codes[0]) != 32 {
		t.Fatalf("recovery code length=%d", len(codes[0]))
	}
	// 兼容历史 SHA1 摘要：旧格式摘要仍可校验通过。
	legacy := hex.EncodeToString(legacyRecoveryHash(codes[2]))
	if !VerifyRecoveryCode(codes[2], legacy) {
		t.Fatal("legacy recovery code verification failed")
	}
}
