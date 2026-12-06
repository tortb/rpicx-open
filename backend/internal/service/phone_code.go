package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/rpicx-open/backend/internal/sms"
)

type PhoneCodeService struct{ redis *redis.Client }

func NewPhoneCodeService(client *redis.Client) (*PhoneCodeService, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	return &PhoneCodeService{redis: client}, nil
}

func (s *PhoneCodeService) SendCode(ctx context.Context, phone, ip string, provider sms.Provider) error {
	phone = strings.TrimSpace(phone)
	if len(phone) < 7 || len(phone) > 32 {
		return errors.New("invalid phone number")
	}
	cooldown := "rpicx:phone-code:cooldown:" + phone
	if provider == nil {
		return errors.New("SMS provider is not configured")
	}
	claim, err := s.redis.SetNX(ctx, cooldown, "pending", time.Minute).Result()
	if err != nil {
		return err
	}
	if !claim {
		return errors.New("请稍后再试，验证码发送间隔为 60 秒")
	}
	// S-66：冷却只在「确定尚未进入发送阶段」的失败上回滚。
	// 一旦调用过 provider.SendCode，无论返回什么错误都保留冷却 ——
	// 运营商可能已经实际下发，清冷却等于让攻击者用失败响应换一次免费重发（重复计费）。
	cooldownSet := false
	sendAttempted := false
	defer func() {
		switch {
		case cooldownSet:
			return
		case sendAttempted:
			if err := s.redis.Set(ctx, cooldown, "1", time.Minute).Err(); err != nil {
				log.Printf("phone code cooldown write failed: %v", err)
			}
		default:
			_ = s.redis.Del(ctx, cooldown).Err()
		}
	}()
	ipKey := "rpicx:phone-code:ip:" + ip
	count, err := s.redis.Incr(ctx, ipKey).Result()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := s.redis.Expire(ctx, ipKey, time.Hour).Err(); err != nil {
			return err
		}
	}
	if count > 10 {
		return errors.New("请求过于频繁，请稍后再试")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64()+100000)
	sendAttempted = true
	if err := provider.SendCode(ctx, phone, code); err != nil {
		return err
	}
	pipe := s.redis.TxPipeline()
	pipe.Set(ctx, "rpicx:phone-code:"+phone, code, 5*time.Minute)
	_, err = pipe.Exec(ctx)
	if err != nil {
		return err
	}
	if err := s.redis.Set(ctx, cooldown, "1", time.Minute).Err(); err != nil {
		return err
	}
	cooldownSet = true
	return nil
}

func (s *PhoneCodeService) ConsumeCode(ctx context.Context, phone, code string) (bool, error) {
	return s.consumeCode(ctx, phone, code)
}

func (s *PhoneCodeService) VerifyCode(ctx context.Context, phone, code string) (bool, error) {
	return s.consumeCode(ctx, phone, code)
}

func (s *PhoneCodeService) consumeCode(ctx context.Context, phone, code string) (bool, error) {
	phone = strings.TrimSpace(phone)
	key := "rpicx:phone-code:" + phone
	failKey := "rpicx:phone-code:fails:" + phone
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
	if result == 1 {
		return true, nil
	}
	switch result {
	case -1:
		return false, errors.New("验证码已失效，请重新发送")
	case -2:
		return false, errors.New("验证码错误")
	default:
		return false, errors.New("验证码已过期或不存在")
	}
}
