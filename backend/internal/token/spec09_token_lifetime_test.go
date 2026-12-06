package token

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// S-46② 回归：用户级 API Token 必须有生命周期约束与数量上限。
// 原实现允许客户端传 2999 年或永久（无最长有效期），也没有数量上限。
func TestIssueEnforcesTokenLifetimeAndCount(t *testing.T) {
	service, _ := newTestService(t)
	userID := uuid.New()

	// 1) 未指定过期时间：给默认有效期，不再默认永久
	issued, err := service.Issue(userID, "默认寿命", []string{ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if issued.Token.ExpiresAt == nil {
		t.Fatal("未指定过期时间时必须落到默认有效期，而不是永久")
	}
	if remaining := time.Until(*issued.Token.ExpiresAt); remaining > DefaultUserTokenLifetime+time.Minute || remaining < DefaultUserTokenLifetime-time.Minute {
		t.Fatalf("默认有效期应约为 %v，实际 %v", DefaultUserTokenLifetime, remaining)
	}
	if _, err := service.Authenticate(issued.Plaintext, ScopeRead, time.Now()); err != nil {
		t.Fatalf("默认 Token 必须可用: %v", err)
	}

	// 2) 超过最长有效期：拒绝（2999 年不再可能）
	tooLong := time.Now().Add(365 * 24 * time.Hour * 3)
	if _, err := service.Issue(userID, "超长", []string{ScopeRead}, &tooLong); !errors.Is(err, ErrTokenLifetimeTooLong) {
		t.Fatalf("超过最长有效期必须被拒，实际 %v", err)
	}
	// 边界内（一年差一点）仍可用
	okExpiry := time.Now().Add(MaxUserTokenLifetime - time.Hour)
	if _, err := service.Issue(userID, "一年", []string{ScopeRead}, &okExpiry); err != nil {
		t.Fatalf("最长有效期内的签发必须成功: %v", err)
	}
	// 已过期签发保持允许（历史语义：签出一把立即失效的钥匙）
	past := time.Now().Add(-time.Second)
	if _, err := service.Issue(userID, "过期", []string{ScopeRead}, &past); err != nil {
		t.Fatalf("过期时间的签发行为必须保持不变: %v", err)
	}

	// 3) 数量上限：当前有效数 = 2（默认 + 一年），补满后拒绝
	issuedCount := 0
	for i := 0; i < MaxActiveUserTokens+5; i++ {
		if _, err := service.Issue(userID, "批量", []string{ScopeRead}, nil); err != nil {
			if !errors.Is(err, ErrTokenLimit) {
				t.Fatalf("第 %d 个: %v", i, err)
			}
			break
		}
		issuedCount++
	}
	if want := MaxActiveUserTokens - 2; issuedCount != want {
		t.Fatalf("上限前应还能签发 %d 个，实际 %d", want, issuedCount)
	}
	if _, err := service.Issue(userID, "超限", []string{ScopeRead}, nil); !errors.Is(err, ErrTokenLimit) {
		t.Fatalf("超过上限必须被拒，实际 %v", err)
	}

	// 4) 撤销腾出名额
	if err := service.Revoke(issued.Token.ID, userID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Issue(userID, "腾位", []string{ScopeRead}, nil); err != nil {
		t.Fatalf("撤销后应能重新签发: %v", err)
	}

	// 5) 越权基线：上限按用户维度统计，其他用户不受影响
	if _, err := service.Issue(uuid.New(), "别人的", []string{ScopeRead}, nil); err != nil {
		t.Fatalf("其他用户不应受本用户上限影响: %v", err)
	}
}
