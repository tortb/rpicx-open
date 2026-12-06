package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/model"
)

var ErrCannotImpersonateSelf = errors.New("cannot impersonate yourself")

type ImpersonationService struct {
	db     *gorm.DB
	logger *audit.Logger
}

func NewImpersonationService(db *gorm.DB, logger *audit.Logger) (*ImpersonationService, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &ImpersonationService{db: db, logger: logger}, nil
}

func (s *ImpersonationService) Start(ctx context.Context, adminID, targetUserID uuid.UUID, ip, ua string) (*model.User, error) {
	if adminID == targetUserID {
		return nil, ErrCannotImpersonateSelf
	}
	var target model.User
	if err := s.db.WithContext(ctx).Where("id = ?", targetUserID).First(&target).Error; err != nil {
		return nil, fmt.Errorf("target user: %w", err)
	}
	if s.logger != nil {
		meta, _ := json.Marshal(map[string]string{"target_email": target.Email})
		_ = s.logger.Log(ctx, audit.Entry{
			ActorID:    &adminID,
			Action:     audit.ActionImpersonateStart,
			Resource:   "user",
			ResourceID: &targetUserID,
			IPAddress:  ip,
			UserAgent:  ua,
			Metadata:   meta,
		})
	}
	return &target, nil
}

func (s *ImpersonationService) End(ctx context.Context, adminID, targetUserID uuid.UUID, ip, ua string) error {
	if s.logger != nil {
		_ = s.logger.Log(ctx, audit.Entry{
			ActorID:    &adminID,
			Action:     audit.ActionImpersonateEnd,
			Resource:   "user",
			ResourceID: &targetUserID,
			IPAddress:  ip,
			UserAgent:  ua,
		})
	}
	return nil
}
