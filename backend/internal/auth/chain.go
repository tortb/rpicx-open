package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

// ClaimStatus 是一次 refresh 使用所对应的链状态（Spec 12 §3）。
type ClaimStatus int

const (
	// ClaimInvalid 令牌不存在、已过期，或不是会话令牌（例如管理员重置链接的随机值）。
	ClaimInvalid ClaimStatus = iota
	// ClaimFresh 首次使用：该令牌已被原子作废，等待 CommitRotation 换上后继。
	ClaimFresh
	// ClaimReplayInGrace 并发容错窗口内的重复使用（多标签页同时刷新同一 Cookie 值）：
	// 容忍并继续换发后继，不判定盗用。
	ClaimReplayInGrace
	// ClaimReuseDetected 已作废且超出窗口的令牌被再次使用 → 判定盗用，
	// 实现方必须在返回前把整条链吊销（RevokeFamily 语义）。
	ClaimReuseDetected
)

// RefreshClaim 是 ClaimRefreshToken 的结果。
type RefreshClaim struct {
	Status   ClaimStatus
	UserID   uuid.UUID
	FamilyID uuid.UUID
}

// ChainStore 承载「会话链」的原子状态转移。一条链 = 一次登录 = sessions 表的一行；
// 链上任意时刻只有一个存活令牌，轮换是原地换发后继而非新建会话行。
type ChainStore interface {
	// BeginChain 原子地建立一条新链：插入会话行（= 链根）与其首个 refresh 令牌。
	BeginChain(session *model.Session, token *model.RefreshToken) error
	// ClaimRefreshToken 定位令牌并判定链状态；Fresh/ReplayInGrace 两种情况下
	// 令牌已被标记为本次使用（revoked_at + grace_until），等待 CommitRotation 收尾。
	ClaimRefreshToken(hash string, now time.Time, grace time.Duration) (RefreshClaim, error)
	// CommitRotation 在同一事务内把后继令牌接进链：吊销链上其他存活令牌、
	// 插入后继、把会话行的 current_token_hash/last_seen_at/expires_at 原地更新。
	CommitRotation(familyID uuid.UUID, successor *model.RefreshToken, now time.Time) error
	// RevokeFamily 吊销整条链（令牌 + 会话行）。
	RevokeFamily(userID, familyID uuid.UUID, now time.Time) error
	// FindRefreshToken 按哈希读取令牌行，供平滑迁移端点校验旧 localStorage 令牌。
	FindRefreshToken(hash string) (*model.RefreshToken, error)
	// RevokeTokenByHash 作废单个令牌（平滑迁移的一次性换取）。
	RevokeTokenByHash(hash string, now time.Time) error
}

// ErrRefreshReused 表示检测到 refresh token 重放，整条会话链已失效。
var ErrRefreshReused = errors.New("refresh token reuse detected")

// errRefreshReused 只在 ClaimRefreshToken 的事务内部用作控制流哨兵：
// 返回它会让外层事务回滚本轮写入，随后单独执行整链吊销。
var errRefreshReused = errors.New("internal: refresh reuse")
