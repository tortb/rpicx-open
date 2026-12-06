package oauth

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMAccountLinkStore struct{ db *gorm.DB }

func NewGORMAccountLinkStore(db *gorm.DB) *GORMAccountLinkStore { return &GORMAccountLinkStore{db: db} }
func (s *GORMAccountLinkStore) FindIdentity(provider, providerID string) (uuid.UUID, error) {
	var identity model.ExternalIdentity
	err := s.db.Where("provider = ? AND provider_id = ?", provider, providerID).First(&identity).Error
	return identity.UserID, err
}
func (s *GORMAccountLinkStore) FindUserByEmail(email string) (uuid.UUID, error) {
	var user model.User
	err := s.db.Where("lower(email) = ?", email).First(&user).Error
	return user.ID, err
}
func (s *GORMAccountLinkStore) CreateIdentity(userID uuid.UUID, identity ExternalIdentity) error {
	if userID == uuid.Nil {
		return errors.New("user id is required")
	}
	return s.db.Create(&model.ExternalIdentity{ID: uuid.New(), UserID: userID, Provider: identity.Provider, ProviderID: identity.ProviderID, Email: identity.Email}).Error
}
func (s *GORMAccountLinkStore) CountIdentities(userID uuid.UUID) (int, error) {
	var count int64
	err := s.db.Model(&model.ExternalIdentity{}).Where("user_id = ? AND deleted_at IS NULL", userID).Count(&count).Error
	return int(count), err
}
func (s *GORMAccountLinkStore) HasPassword(userID uuid.UUID) (bool, error) {
	var user model.User
	if err := s.db.Select("password_hash").First(&user, "id = ?", userID).Error; err != nil {
		return false, err
	}
	return user.PasswordHash != "", nil
}
func (s *GORMAccountLinkStore) ListIdentities(userID uuid.UUID) ([]model.ExternalIdentity, error) {
	var identities []model.ExternalIdentity
	err := s.db.Where("user_id = ? AND deleted_at IS NULL", userID).Order("provider").Find(&identities).Error
	return identities, err
}

func (s *GORMAccountLinkStore) DeleteIdentity(userID uuid.UUID, provider, providerID string) error {
	result := s.db.Where("user_id = ? AND provider = ? AND provider_id = ?", userID, provider, providerID).Delete(&model.ExternalIdentity{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
