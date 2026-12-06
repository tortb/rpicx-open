package auth

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type GORMStore struct {
	db *gorm.DB
}

func NewGORMStore(db *gorm.DB) *GORMStore { return &GORMStore{db: db} }

func (s *GORMStore) CreateUser(user *model.User) error {
	if user.Email == "" {
		return s.db.Omit("Email").Create(user).Error
	}
	return s.db.Create(user).Error
}
func (s *GORMStore) CreateSession(session *model.Session) error { return s.db.Create(session).Error }
func (s *GORMStore) FindMFA(userID uuid.UUID) (*model.MFAFactor, error) {
	var factor model.MFAFactor
	err := s.db.Where("user_id = ? AND deleted_at IS NULL", userID).First(&factor).Error
	return &factor, err
}
func (s *GORMStore) SaveMFA(factor *model.MFAFactor) error { return s.db.Save(factor).Error }
func (s *GORMStore) DeleteMFA(userID uuid.UUID) error {
	return s.db.Where("user_id = ?", userID).Delete(&model.MFAFactor{}).Error
}
func (s *GORMStore) ConsumeRecoveryCode(userID uuid.UUID, code string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var factor model.MFAFactor
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND enabled = true", userID).First(&factor).Error; err != nil {
			return err
		}
		var hashes []string
		if err := json.Unmarshal(factor.RecoveryHashes, &hashes); err != nil {
			return err
		}
		found := false
		remaining := make([]string, 0, len(hashes))
		for _, hash := range hashes {
			if !found && security.VerifyRecoveryCode(code, hash) {
				found = true
				continue
			}
			remaining = append(remaining, hash)
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		updated, err := json.Marshal(remaining)
		if err != nil {
			return err
		}
		return tx.Model(&factor).Update("recovery_hashes", updated).Error
	})
}
func (s *GORMStore) FindRefreshToken(hash string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := s.db.Where("token_hash = ?", hash).First(&token).Error
	return &token, err
}

// BeginChain 原子建立一条会话链：会话行是链根，首个 refresh 令牌以 session.id 作为 family_id。
// 令牌行的 family_id 一旦写入就不再变化，轮换出的所有后继都指向同一链。
func (s *GORMStore) BeginChain(session *model.Session, token *model.RefreshToken) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(session).Error; err != nil {
			return err
		}
		return tx.Create(token).Error
	})
}

// ClaimRefreshToken 是整个轮换协议里唯一做状态判定的地方，因此整段走
// SELECT ... FOR UPDATE 串行化同一令牌的并发请求：多标签页同时刷新同一个
// Cookie 值时，后到的那个只能看到前一个已经写下的 revoked_at/grace_until。
func (s *GORMStore) ClaimRefreshToken(hash string, now time.Time, grace time.Duration) (RefreshClaim, error) {
	claim := RefreshClaim{Status: ClaimInvalid}
	var reuseUser, reuseFamily uuid.UUID
	var reused bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var token model.RefreshToken
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", hash).First(&token).Error; err != nil {
			return err
		}
		claim.UserID, claim.FamilyID = token.UserID, familyIDOf(&token)
		// 管理员强制重置落进本表的随机值不是会话令牌，即便哈希撞上也不得换发。
		if token.Kind == model.RefreshKindResetLink {
			return gorm.ErrRecordNotFound
		}
		switch {
		case !token.ExpiresAt.After(now):
			return gorm.ErrRecordNotFound
		case token.RevokedAt == nil:
			if err := tx.Model(&token).Updates(map[string]any{"revoked_at": now, "last_used_at": now, "grace_until": now.Add(grace)}).Error; err != nil {
				return err
			}
			claim.Status = ClaimFresh
			return nil
		case token.GraceUntil == nil:
			// 只有轮换会写下 grace_until；登出/改密/封禁/吊销留下的作废令牌没有窗口，
			// 再被使用属于「凭据已失效」，不是盗用 —— 否则用户自己登出一次就会被记成被盗。
			return gorm.ErrRecordNotFound
		case token.GraceUntil.After(now):
			// 窗口内的并发重放：容忍，但**不延长**窗口。窗口终点只由首次轮换写入，
			// 否则持已作废旧令牌的攻击者每 grace 间隔重放一次就能无限续期，
			// 复用检测与 OnRefreshReuse 告警永远不会触发（审查 H1）。
			if err := tx.Model(&token).Update("last_used_at", now).Error; err != nil {
				return err
			}
			claim.Status = ClaimReplayInGrace
			return nil
		default:
			reuseUser, reuseFamily, reused = token.UserID, familyIDOf(&token), true
			claim.Status = ClaimReuseDetected
			return errRefreshReused
		}
	})
	if reused {
		// 盗用判定必须生效，即使上面的事务已回滚状态写入。
		// 吊销范围取「该用户的全部会话」而不只是本条链：这是 Spec 09 已有的强度，
		// 本 Spec 不得降低（总体要求「不得降低现有安全强度」）。
		if revokeErr := s.RevokeAllSessions(reuseUser, now); revokeErr != nil {
			return RefreshClaim{Status: ClaimInvalid}, revokeErr
		}
		return RefreshClaim{UserID: reuseUser, FamilyID: reuseFamily, Status: ClaimReuseDetected}, nil
	}
	if err != nil {
		return RefreshClaim{Status: ClaimInvalid}, err
	}
	return claim, nil
}

// CommitRotation 把后继令牌接进链：先清掉链上其它存活令牌（正常只有旧令牌，
// 它已在 Claim 里作废；这里是防并发改动兜底），再插入后继并原地更新会话行。
func (s *GORMStore) CommitRotation(familyID uuid.UUID, successor *model.RefreshToken, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.RefreshToken{}).
			Where("family_id = ? AND token_hash <> ? AND revoked_at IS NULL", familyID, successor.TokenHash).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		if err := tx.Create(successor).Error; err != nil {
			return err
		}
		return tx.Model(&model.Session{}).Where("id = ?", familyID).Updates(map[string]any{
			"refresh_token":      successor.TokenHash,
			"current_token_hash": successor.TokenHash,
			"last_seen_at":       now,
			"expires_at":         successor.ExpiresAt,
		}).Error
	})
}

func (s *GORMStore) RevokeFamily(userID, familyID uuid.UUID, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.RefreshToken{}).
			Where("user_id = ? AND family_id = ? AND revoked_at IS NULL", userID, familyID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		return tx.Model(&model.Session{}).
			Where("id = ? AND user_id = ? AND revoked_at IS NULL", familyID, userID).
			Update("revoked_at", now).Error
	})
}

func (s *GORMStore) RevokeTokenByHash(hash string, now time.Time) error {
	return s.db.Model(&model.RefreshToken{}).Where("token_hash = ? AND revoked_at IS NULL", hash).
		Updates(map[string]any{"revoked_at": now, "last_used_at": now}).Error
}

// familyIDOf 取令牌所属链；历史行未补 family 时退回它的会话（迁移 0073 已回填，
// 这里只为防御未跑迁移的开发库）。
func familyIDOf(token *model.RefreshToken) uuid.UUID {
	if token.FamilyID != nil && *token.FamilyID != uuid.Nil {
		return *token.FamilyID
	}
	if token.SessionID != nil {
		return *token.SessionID
	}
	return token.ID
}

func (s *GORMStore) RevokeAllSessions(userID uuid.UUID, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", now).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", now).Error; err != nil {
			return err
		}
		// 递增 token_version：立即吊销该用户所有已签发的 Access Token，而不必等其 15 分钟过期。
		return tx.Model(&model.User{}).Where("id = ?", userID).
			Update("token_version", gorm.Expr("token_version + 1")).Error
	})
}

// ResetPassword sets a new password hash for the user and invalidates (revokes)
// all of their existing sessions so previously issued tokens can no longer be
// refreshed after a password reset.
func (s *GORMStore) ResetPassword(userID uuid.UUID, passwordHash string) error {
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", userID).
			Update("password_hash", passwordHash).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", userID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		// 递增 token_version：改密后旧 Access Token 立即失效（避免改密前泄露的 token 继续可用）。
		return tx.Model(&model.User{}).Where("id = ?", userID).
			Update("token_version", gorm.Expr("token_version + 1")).Error
	})
}

// UpdatePasswordHash 仅更新密码哈希，不触碰会话与令牌，
// 用于 bcrypt → Argon2id 的透明升级（安全审查问题 19）。
func (s *GORMStore) UpdatePasswordHash(userID uuid.UUID, passwordHash string) error {
	return s.db.Model(&model.User{}).Where("id = ?", userID).Update("password_hash", passwordHash).Error
}

func (s *GORMStore) FindUserByPhone(phone string) (*model.User, error) {
	var user model.User
	err := s.db.Where("phone = ?", phone).First(&user).Error
	return &user, err
}
func (s *GORMStore) BindPhone(userID uuid.UUID, phone string) error {
	return s.db.Model(&model.User{}).Where("id = ? AND phone IS NULL", userID).Updates(map[string]any{"phone": phone, "phone_verified": true}).Error
}

func (s *GORMStore) FindUserByEmail(email string) (*model.User, error) {
	var user model.User
	err := s.db.Where("email = ?", email).First(&user).Error
	return &user, err
}

func (s *GORMStore) FindUserByID(id uuid.UUID) (*model.User, error) {
	var user model.User
	err := s.db.First(&user, "id = ?", id).Error
	return &user, err
}

func (s *GORMStore) ListSessions(userID uuid.UUID, now time.Time) ([]model.Session, error) {
	var sessions []model.Session
	err := s.db.Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).Order("last_seen_at DESC").Find(&sessions).Error
	return sessions, err
}

// RevokeSession 吊销单条会话链（一台设备）。
// 这里**不**递增 token_version：否则在一台设备上登出会把该用户其他设备的
// Access Token 一起打失效。本设备已签发的 Access Token 由 sid 存活校验即时失效
// （middleware.RequireJWTWithKeyAndUserStore 会检查会话行是否已吊销）。
func (s *GORMStore) RevokeSession(userID, sessionID uuid.UUID, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Session{}).Where("id = ? AND user_id = ? AND revoked_at IS NULL", sessionID, userID).Update("revoked_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&model.RefreshToken{}).Where("family_id = ? AND revoked_at IS NULL", sessionID).Update("revoked_at", now).Error
	})
}
func (s *GORMStore) RevokeOtherSessions(userID, currentSessionID uuid.UUID, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Session{}).Where("user_id = ? AND id <> ? AND revoked_at IS NULL", userID, currentSessionID).Update("revoked_at", now).Error; err != nil {
			return err
		}
		return tx.Model(&model.RefreshToken{}).Where("user_id = ? AND family_id <> ? AND revoked_at IS NULL", userID, currentSessionID).Update("revoked_at", now).Error
	})
}
