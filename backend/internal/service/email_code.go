package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/rpicx-open/backend/internal/mail"
)

// Purpose distinguishes why a code was issued so codes for different flows
// (login/register vs password reset) do not collide or get reused cross-flow.
type CodePurpose string

const (
	PurposeLogin     CodePurpose = "login"
	PurposePassword  CodePurpose = "password"
	PurposePhoneBind CodePurpose = "phone_bind"
)

type EmailCodeService struct {
	redis *redis.Client
}

func NewEmailCodeService(redisClient *redis.Client) (*EmailCodeService, error) {
	if redisClient == nil {
		return nil, errors.New("redis client is required")
	}
	return &EmailCodeService{redis: redisClient}, nil
}

func generateEmailCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}

func codeKey(email string, purpose CodePurpose) string {
	if purpose == "" {
		purpose = PurposeLogin
	}
	return "rpicx:email-code:" + string(purpose) + ":" + email
}

// TouchCooldown 只写入发送冷却、不发信：供「不应发送但需保持响应一致」的分支使用，
// 避免通过重发间隔差异枚举邮箱是否已注册/已绑定（审查 L5）。
func (s *EmailCodeService) TouchCooldown(ctx context.Context, email string, purpose CodePurpose) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return
	}
	s.redis.Set(ctx, "rpicx:email-code:cooldown:"+string(purpose)+":"+email, "1", 60*time.Second)
}

// SendCode 发送验证码邮件。locale 决定模板语言（Spec 09）：调用方按账号偏好或 Accept-Language 解析。
func (s *EmailCodeService) SendCode(ctx context.Context, email, ip string, purpose CodePurpose, mailer mail.Provider, locale mail.Locale) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return errors.New("email is required")
	}
	if mailer == nil {
		return errors.New("邮件服务未配置")
	}
	// Rate limit: same email, 60s cooldown
	cooldownKey := "rpicx:email-code:cooldown:" + string(purpose) + ":" + email
	if exists, _ := s.redis.Exists(ctx, cooldownKey).Result(); exists > 0 {
		return errors.New("请稍后再试，验证码发送间隔为 60 秒")
	}
	// Rate limit: same IP, 10 per hour
	ipKey := "rpicx:email-code:ip:" + ip
	if count, _ := s.redis.Incr(ctx, ipKey).Result(); count == 1 {
		s.redis.Expire(ctx, ipKey, time.Hour)
	}
	if count, _ := s.redis.Get(ctx, ipKey).Int(); count > 10 {
		return errors.New("请求过于频繁，请稍后再试")
	}

	code, err := generateEmailCode()
	if err != nil {
		return err
	}
	key := codeKey(email, purpose)
	if err := s.redis.Set(ctx, key, code, 5*time.Minute).Err(); err != nil {
		return err
	}
	s.redis.Set(ctx, cooldownKey, "1", 60*time.Second)

	if err := mailer.Send(ctx, mail.Message{
		To: email, Subject: mail.VerificationSubject(locale),
		HTMLBody: mail.VerificationCode(locale, code),
	}); err != nil {
		return fmt.Errorf("邮件发送失败: %w", err)
	}
	return nil
}

func (s *EmailCodeService) VerifyCode(ctx context.Context, email string, purpose CodePurpose, code string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	key := codeKey(email, purpose)
	failKey := "rpicx:email-code:fails:" + string(purpose) + ":" + email
	result, err := s.redis.Eval(ctx, `
local fails = tonumber(redis.call('GET', KEYS[2]) or '0')
if fails >= 5 then redis.call('DEL', KEYS[1], KEYS[2]); return -1 end
local stored = redis.call('GET', KEYS[1])
if not stored then return 0 end
if stored ~= ARGV[1] then
  local n = redis.call('INCR', KEYS[2])
  if n == 1 then redis.call('EXPIRE', KEYS[2], 300) end
  return -2
end
redis.call('DEL', KEYS[1], KEYS[2])
return 1`, []string{key, failKey}, code).Int()
	if err != nil {
		return false, err
	}
	switch result {
	case 1:
		return true, nil
	case -1:
		return false, errors.New("验证码已失效，请重新发送")
	case -2:
		return false, errors.New("验证码错误")
	default:
		return false, errors.New("验证码已过期或不存在")
	}
}
