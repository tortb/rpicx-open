package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// TestDescribeThrottleKeyScopesAndHashes 锁定/解锁审计只针对登录账号维度，
// 且账号必须以不可逆短标识入档（锁定事件长期留存，不能写邮箱明文）。
func TestDescribeThrottleKeyScopesAndHashes(t *testing.T) {
	dimension, hash, ok := describeThrottleKey("login:account:User@Example.com")
	if !ok || dimension != "account" {
		t.Fatalf("账号维度解析失败: ok=%v dimension=%q", ok, dimension)
	}
	sum := sha256.Sum256([]byte("user@example.com"))
	if want := hex.EncodeToString(sum[:8]); hash != want {
		t.Fatalf("账号哈希 = %q，want %q（须小写归一化后取前 8 字节）", hash, want)
	}
	if strings.Contains(hash, "@") || len(hash) != 16 {
		t.Fatalf("哈希不应含明文账号: %q", hash)
	}

	if dimension, _, ok := describeThrottleKey("login:account:user@example.com|203.0.113.9"); !ok || dimension != "account_ip" {
		t.Fatalf("账号×IP 维度解析失败: ok=%v dimension=%q", ok, dimension)
	}

	// 其它键（注册 IP、MFA、验证码等）不产生锁定审计，避免刷屏与误报。
	for _, key := range []string{"register:ip:203.0.113.9", "mfa:user:abc", "login:ip:203.0.113.9"} {
		if _, _, ok := describeThrottleKey(key); ok {
			t.Fatalf("非登录账号维度的键不应触发锁定审计: %q", key)
		}
	}
}
