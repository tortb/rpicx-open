package handler

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// MFAChallengeStore 保存一次性 MFA challenge 与其绑定的用户。
// 第一因素（密码/验证码/OAuth）通过后签发 challenge，第二因素校验必须消费该
// challenge 才能确定 user_id，从而避免仅凭 user_id 即可通过第二因素（MFA 降级）。
type MFAChallengeStore interface {
	SaveChallenge(challenge string, userID uuid.UUID, ttl time.Duration) error
	ConsumeChallenge(challenge string) (uuid.UUID, error)
}

const mfaChallengeTTL = 5 * time.Minute

// issueMFAChallenge 生成一次性 challenge 并绑定第一因素已通过的用户。
// 返回 false 表示 challenge 基础设施不可用，调用方应拒绝本次登录（fail-closed）。
func issueMFAChallenge(store MFAChallengeStore, userID uuid.UUID) (string, bool) {
	if store == nil || userID == uuid.Nil {
		return "", false
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", false
	}
	challenge := base64.RawURLEncoding.EncodeToString(raw)
	if err := store.SaveChallenge(challenge, userID, mfaChallengeTTL); err != nil {
		return "", false
	}
	return challenge, true
}
