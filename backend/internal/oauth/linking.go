package oauth

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

var (
	ErrIdentityAlreadyLinked = errors.New("external identity is already linked")
	ErrEmailConflict         = errors.New("an account with this email already exists")
	ErrLastLoginMethod       = errors.New("at least one login method must remain")
)

type AccountLinkStore interface {
	FindIdentity(provider, providerID string) (uuid.UUID, error)
	FindUserByEmail(email string) (uuid.UUID, error)
	CreateIdentity(userID uuid.UUID, identity ExternalIdentity) error
	CountIdentities(userID uuid.UUID) (int, error)
	HasPassword(userID uuid.UUID) (bool, error)
	ListIdentities(userID uuid.UUID) ([]model.ExternalIdentity, error)
	DeleteIdentity(userID uuid.UUID, provider, providerID string) error
}

type LinkResult struct {
	UserID               uuid.UUID
	Created              bool
	RequiresConfirmation bool
}

func LinkExternalIdentity(store AccountLinkStore, identity ExternalIdentity, allowEmailLink bool) (LinkResult, error) {
	if store == nil || identity.Provider == "" || identity.ProviderID == "" || identity.Email == "" {
		return LinkResult{}, errors.New("invalid external identity")
	}
	if userID, err := store.FindIdentity(identity.Provider, identity.ProviderID); err == nil {
		return LinkResult{UserID: userID}, nil
	}
	if userID, err := store.FindUserByEmail(strings.ToLower(strings.TrimSpace(identity.Email))); err == nil {
		// A1 修复：邮箱未被身份提供方断言为已验证时，一律不自动挂接到已有账号，
		// 也不接受客户端的 confirm_link 标记 —— 否则任何人把受害者邮箱加进自己的
		// 第三方账号即可接管该账号。改由 completePendingIdentity 走邮箱验证码流程。
		if !allowEmailLink || !identity.EmailVerified {
			return LinkResult{UserID: userID, RequiresConfirmation: true}, ErrEmailConflict
		}
		if err := store.CreateIdentity(userID, identity); err != nil {
			return LinkResult{}, err
		}
		return LinkResult{UserID: userID, Created: true}, nil
	}
	return LinkResult{}, ErrEmailConflict
}

func UnlinkExternalIdentity(store AccountLinkStore, userID uuid.UUID, provider, providerID string) error {
	if store == nil {
		return errors.New("account link store is required")
	}
	count, err := store.CountIdentities(userID)
	if err != nil {
		return err
	}
	hasPassword, err := store.HasPassword(userID)
	if err != nil {
		return err
	}
	if count <= 1 && !hasPassword {
		return ErrLastLoginMethod
	}
	return store.DeleteIdentity(userID, provider, providerID)
}
