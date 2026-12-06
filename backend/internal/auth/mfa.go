package auth

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

var (
	ErrMFAAlreadyEnabled = errors.New("MFA is already enabled")
	ErrMFANotEnabled     = errors.New("MFA is not enabled")
)

type MFAStore interface {
	FindMFA(userID uuid.UUID) (*model.MFAFactor, error)
	SaveMFA(factor *model.MFAFactor) error
	DeleteMFA(userID uuid.UUID) error
	ConsumeRecoveryCode(userID uuid.UUID, code string) error
}

// TOTPReplayGuard 记录已使用过的 TOTP 时间步，阻止同一 6 位验证码在
// ±1 步长窗口内被重复用于登录或其他敏感操作（审查 L4）。
type TOTPReplayGuard interface {
	// Claim 在时间步首次出现时返回 true；已被使用过返回 false。
	Claim(userID uuid.UUID, step int64) bool
}

type MFAService struct {
	store     MFAStore
	encrypter *security.Encrypter
	replay    TOTPReplayGuard
}

func NewMFAService(store MFAStore, encrypters ...*security.Encrypter) (*MFAService, error) {
	if store == nil {
		return nil, errors.New("MFA store is required")
	}
	var encrypter *security.Encrypter
	if len(encrypters) > 0 {
		encrypter = encrypters[0]
	}
	return &MFAService{store: store, encrypter: encrypter}, nil
}

type MFASetup struct {
	Secret        string   `json:"secret"`
	OTPAuthURI    string   `json:"otpauth_uri"`
	RecoveryCodes []string `json:"recovery_codes"`
}

func (s *MFAService) BeginSetup(userID uuid.UUID, email string) (MFASetup, error) {
	if userID == uuid.Nil {
		return MFASetup{}, ErrInvalidMFA
	}
	// 已有 factor：已启用则拒绝；未启用则复用其 ID（mfa_factors.user_id 唯一，
	// 重复 setup 直接 INSERT 新记录会触发唯一约束冲突）。
	existing, findErr := s.store.FindMFA(userID)
	if findErr == nil && existing.Enabled {
		return MFASetup{}, ErrMFAAlreadyEnabled
	}
	// 当 handler 未提供邮箱时，尝试从用户存储解析，保证 otpauth URI/二维码包含账号名。
	if email == "" {
		if userStore, ok := s.store.(interface {
			FindUserByID(id uuid.UUID) (*model.User, error)
		}); ok {
			if user, err := userStore.FindUserByID(userID); err == nil {
				email = user.Email
			}
		}
	}
	secret, err := security.GenerateTOTPSecret()
	if err != nil {
		return MFASetup{}, err
	}
	codes, err := security.GenerateRecoveryCodes(10)
	if err != nil {
		return MFASetup{}, err
	}
	hashes := make([]string, len(codes))
	for i, code := range codes {
		hash, hashErr := security.HashRecoveryCode(code)
		if hashErr != nil {
			return MFASetup{}, hashErr
		}
		hashes[i] = hash
	}
	encoded, _ := json.Marshal(hashes)
	storedSecret := secret
	if s.encrypter != nil {
		storedSecret, err = s.encrypter.EncryptString(secret, "mfa:"+userID.String())
		if err != nil {
			return MFASetup{}, err
		}
	}
	factorID := uuid.New()
	if findErr == nil && existing != nil {
		factorID = existing.ID
	}
	if err := s.store.SaveMFA(&model.MFAFactor{ID: factorID, UserID: userID, TOTPSecret: storedSecret, RecoveryHashes: encoded, Enabled: false}); err != nil {
		return MFASetup{}, err
	}
	return MFASetup{Secret: secret, OTPAuthURI: security.OTPAuthURI(secret, email, "rpicx-open"), RecoveryCodes: codes}, nil
}
func (s *MFAService) secret(userID uuid.UUID, stored string) (string, error) {
	if s.encrypter == nil {
		return stored, nil
	}
	return s.encrypter.DecryptString(stored, "mfa:"+userID.String())
}

// SetTOTPReplayGuard 注入重放抑制器；未注入时行为与旧版一致。
func (s *MFAService) SetTOTPReplayGuard(guard TOTPReplayGuard) { s.replay = guard }

// verifyTOTPOnce 校验验证码并原子占用其时间步；同一验证码不能第二次通过。
func (s *MFAService) verifyTOTPOnce(userID uuid.UUID, secret, code string) bool {
	step, ok := security.VerifyTOTPStep(secret, code, time.Now())
	if !ok {
		return false
	}
	if s.replay != nil && !s.replay.Claim(userID, step) {
		return false
	}
	return true
}

func (s *MFAService) Enable(userID uuid.UUID, code string) error {
	factor, err := s.store.FindMFA(userID)
	if err != nil {
		return ErrMFANotEnabled
	}
	if factor.Enabled {
		return ErrMFAAlreadyEnabled
	}
	secret, err := s.secret(userID, factor.TOTPSecret)
	if err != nil {
		return ErrInvalidMFA
	}
	if !s.verifyTOTPOnce(userID, secret, code) {
		return ErrInvalidMFA
	}
	factor.Enabled = true
	return s.store.SaveMFA(factor)
}
func (s *MFAService) Disable(userID uuid.UUID, code string) error {
	factor, err := s.store.FindMFA(userID)
	if err != nil || !factor.Enabled {
		return ErrMFANotEnabled
	}
	secret, err := s.secret(userID, factor.TOTPSecret)
	if err != nil {
		return ErrInvalidMFA
	}
	if !s.verifyTOTPOnce(userID, secret, code) {
		return ErrInvalidMFA
	}
	return s.store.DeleteMFA(userID)
}
func (s *MFAService) VerifyRecovery(userID uuid.UUID, code string) error {
	factor, err := s.store.FindMFA(userID)
	if err != nil || !factor.Enabled {
		return ErrMFANotEnabled
	}
	return s.store.ConsumeRecoveryCode(userID, code)
}

// GetFactor 返回用户当前的 MFA 因子（可能不存在或尚未启用）。
func (s *MFAService) GetFactor(userID uuid.UUID) (*model.MFAFactor, error) {
	return s.store.FindMFA(userID)
}

// RegenerateRecoveryCodes 在 MFA 已启用时，校验当前 TOTP 验证码后重新生成一组新的恢复码，
// 旧恢复码将立即失效。返回的明文恢复码仅在本次响应中出现一次。
func (s *MFAService) RegenerateRecoveryCodes(userID uuid.UUID, code string) ([]string, error) {
	if userID == uuid.Nil {
		return nil, ErrInvalidMFA
	}
	factor, err := s.store.FindMFA(userID)
	if err != nil || !factor.Enabled {
		return nil, ErrMFANotEnabled
	}
	secret, err := s.secret(userID, factor.TOTPSecret)
	if err != nil {
		return nil, ErrInvalidMFA
	}
	if !s.verifyTOTPOnce(userID, secret, code) {
		return nil, ErrInvalidMFA
	}
	codes, err := security.GenerateRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, len(codes))
	for i, c := range codes {
		hash, hashErr := security.HashRecoveryCode(c)
		if hashErr != nil {
			return nil, hashErr
		}
		hashes[i] = hash
	}
	encoded, _ := json.Marshal(hashes)
	factor.RecoveryHashes = encoded
	if err := s.store.SaveMFA(factor); err != nil {
		return nil, err
	}
	return codes, nil
}
