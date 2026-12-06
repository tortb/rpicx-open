package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// Argon2id PHC string format:
// $argon2id$v=<version>$m=<memory>,t=<time>,p=<threads>$<salt>$<hash>

// DefaultArgon2Params is the OWASP-recommended baseline for Argon2id
// (64 MiB memory, 3 iterations, 2 threads) with a 32-byte derived key.
var DefaultArgon2Params = Argon2Params{Memory: 64 * 1024, Time: 3, Threads: 2, KeyLen: 32}

type Argon2Params struct {
	Memory  uint32
	Time    uint32
	Threads uint8
	KeyLen  uint32
}

// HashPassword hashes a password with Argon2id and returns a self-describing
// PHC string that carries the parameters used.
func HashPassword(password string) (string, error) {
	return HashPasswordWith(password, DefaultArgon2Params)
}

// HashPasswordWith hashes a password with Argon2id using explicit parameters
// (useful for tests with reduced cost).
func HashPasswordWith(password string, p Argon2Params) (string, error) {
	if p.Memory == 0 || p.Time == 0 || p.Threads == 0 || p.KeyLen == 0 {
		return "", errors.New("invalid argon2id parameters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash)), nil
}

// VerifyPassword checks a password against an Argon2id PHC string. For
// backward compatibility it also accepts legacy bcrypt hashes (verify-only;
// such accounts are upgraded on the next password change).
func VerifyPassword(hash, password string) (bool, error) {
	if strings.HasPrefix(hash, "$argon2id$") {
		return verifyArgon2id(hash, password)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return false, nil
	}
	return true, nil
}

func verifyArgon2id(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid argon2id hash")
	}
	if !strings.HasPrefix(parts[2], "v=") {
		return false, errors.New("invalid argon2id version")
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil {
		return false, fmt.Errorf("invalid argon2id version: %w", err)
	}
	if version != argon2.Version {
		return false, fmt.Errorf("unsupported argon2id version %d", version)
	}
	var p Argon2Params
	for _, kv := range strings.Split(parts[3], ",") {
		key, value, ok := strings.Cut(kv, "=")
		if !ok {
			return false, fmt.Errorf("invalid argon2id params %q", parts[3])
		}
		switch key {
		case "m":
			p.Memory, err = parseUint(value)
		case "t":
			p.Time, err = parseUint(value)
		case "p":
			var threads uint64
			threads, err = strconv.ParseUint(value, 10, 8)
			p.Threads = uint8(threads)
		default:
			return false, fmt.Errorf("unknown argon2id param %q", key)
		}
		if err != nil {
			return false, err
		}
	}
	if p.Memory == 0 || p.Time == 0 || p.Threads == 0 {
		return false, errors.New("missing argon2id parameters")
	}
	// 参数全部取自存储串，必须设上界：否则一条被写坏的哈希（m=104857600 即 100 GiB）
	// 就能让校验方按该参数分配内存，把「读库」放大成拒绝服务。
	// 上界取 1 GiB / 32 轮 / 16 线程，远高于 OWASP 基线（64 MiB, t=3, p=2），不影响既有账号。
	if p.Memory > 1024*1024 {
		return false, fmt.Errorf("argon2id memory cost %d KiB exceeds the allowed maximum", p.Memory)
	}
	if p.Time > 32 {
		return false, fmt.Errorf("argon2id time cost %d exceeds the allowed maximum", p.Time)
	}
	if p.Threads > 16 {
		return false, fmt.Errorf("argon2id parallelism %d exceeds the allowed maximum", p.Threads)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decode salt: %w", err)
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("decode hash: %w", err)
	}
	// KeyLen 同样来自存储串：先定界再转换（合法哈希为 32 字节，64 已很宽松），
	// 否则一条超大哈希就能让校验方按该长度分配。
	if len(expected) == 0 || len(expected) > 64 {
		return false, fmt.Errorf("argon2id key length %d is out of range", len(expected))
	}
	p.KeyLen = uint32(len(expected))
	actual := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func parseUint(value string) (uint32, error) {
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(parsed), nil
}
