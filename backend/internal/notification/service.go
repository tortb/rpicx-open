package notification

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/model"
)

// Service 邮件通知服务，负责构造邮件并发送，同时记录已发送标记防重复。
type Service struct {
	db       *gorm.DB
	mailer   mail.Provider
	fromName string
}

func NewService(db *gorm.DB, mailer mail.Provider, fromName string) (*Service, error) {
	if db == nil || mailer == nil {
		return nil, errors.New("notification db and mailer are required")
	}
	if fromName == "" {
		fromName = "rpicx"
	}
	return &Service{db: db, mailer: mailer, fromName: fromName}, nil
}

// SendAssetBlocked 发送违规内容通知。
func (s *Service) SendAssetBlocked(ctx context.Context, userEmail, fileName, assetID, reason string) error {
	ref := string(model.NotifAssetBlocked) + ":" + assetID
	if s.alreadySent(ctx, ref) {
		return nil
	}
	loc := s.localeFor(ctx, userEmail)
	html := mail.AssetBlocked(loc, fileName, reason)
	if err := s.send(ctx, userEmail, mail.AssetBlockedSubject(loc, fileName), html); err != nil {
		return err
	}
	return s.markSent(ctx, model.NotifAssetBlocked, assetID, userEmail)
}

// SendNodeHealthAlert 发送节点健康告警邮件（支持多个收件人，防重复）。referenceID 用作唯一引用，
// 相同 referenceID 只发送一次（StatusChange + nodeID + 目标状态 组合）；全部收件人尝试后统一标记。
func (s *Service) SendNodeHealthAlert(ctx context.Context, alertEmails []string, title, body string, referenceID string) error {
	ref := string(model.NotifNodeHealth) + ":" + referenceID
	if s.alreadySent(ctx, ref) {
		return nil
	}
	var lastErr error
	sent := 0
	for _, raw := range alertEmails {
		email := strings.TrimSpace(raw)
		if email == "" {
			continue
		}
		if err := s.send(ctx, email, title, "<div style=\"font-family:sans-serif\">"+body+"</div>"); err != nil {
			lastErr = err
			log.Printf("notification: node health alert to %s: %v", email, err)
			continue
		}
		sent++
	}
	if sent == 0 {
		return lastErr
	}
	return s.markSent(ctx, model.NotifNodeHealth, referenceID, alertEmails[0])
}

// SendLogExportDone 发送「异步日志导出已完成」（Spec 17-2）。
// 收件人是发起人自己（管理员账号），不是普通用户，因此不查用户语言以外的额外同意；
// 失败由调用方记 warn——导出已经成功，不能因为一封信没送出去把任务判成失败。
func (s *Service) SendLogExportDone(ctx context.Context, to, fileName string, rowCount int64, expiresAt string, taskID string) error {
	ref := string(model.NotifLogExportDone) + ":" + taskID
	if s.alreadySent(ctx, ref) {
		return nil
	}
	loc := s.localeFor(ctx, to)
	if err := s.send(ctx, to, mail.LogExportDoneSubject(loc, fileName),
		mail.LogExportDone(loc, fileName, rowCount, expiresAt)); err != nil {
		return err
	}
	return s.markSent(ctx, model.NotifLogExportDone, taskID, to)
}

func (s *Service) alreadySent(ctx context.Context, referenceID string) bool {
	var count int64
	if err := s.db.WithContext(ctx).Model(&model.NotificationSent{}).Where("type || ':' || reference_id = ?", referenceID).Count(&count).Error; err != nil {
		log.Printf("notification dedup query failed: %v", err)
		return false
	}
	return count > 0
}

func (s *Service) markSent(ctx context.Context, notifType, referenceID, email string) error {
	entry := &model.NotificationSent{
		ID:             uuid.New(),
		Type:           notifType,
		ReferenceID:    referenceID,
		RecipientEmail: email,
	}
	// INSERT IGNORE 防并发重复
	return s.db.WithContext(ctx).Where(model.NotificationSent{Type: notifType, ReferenceID: referenceID}).FirstOrCreate(entry).Error
}

func (s *Service) send(ctx context.Context, to, subject, html string) error {
	return s.mailer.Send(ctx, mail.Message{
		To:       to,
		Subject:  subject,
		HTMLBody: html,
	})
}

// localeFor 按收件人邮箱查其账号语言偏好（Spec 09）；查不到时回落简中。
func (s *Service) localeFor(ctx context.Context, email string) mail.Locale {
	var user model.User
	if err := s.db.WithContext(ctx).Select("preferred_language").Where("email = ?", email).First(&user).Error; err == nil {
		return mail.NormalizeLocale(user.PreferredLanguage)
	}
	return mail.LocaleZhCN
}

// GetUserEmail 从数据库获取用户邮箱。
func GetUserEmail(ctx context.Context, db *gorm.DB, userID uuid.UUID) (string, error) {
	var user model.User
	if err := db.WithContext(ctx).Select("email").First(&user, "id = ?", userID).Error; err != nil {
		return "", err
	}
	return user.Email, nil
}
