package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type WebhookConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewWebhookConfigService(db *gorm.DB, encrypter *security.Encrypter) (*WebhookConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("webhook config dependencies are required")
	}
	return &WebhookConfigService{db: db, encrypter: encrypter}, nil
}

type WebhookConfigInput struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Secret  string   `json:"secret"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
}
type WebhookConfigView struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	Enabled   bool      `json:"enabled"`
	CreatedAt string    `json:"created_at"`
}

func (s *WebhookConfigService) List(ctx context.Context) ([]WebhookConfigView, error) {
	var configs []model.WebhookConfig
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&configs).Error; err != nil {
		return nil, err
	}
	views := make([]WebhookConfigView, 0, len(configs))
	for _, config := range configs {
		var events []string
		_ = json.Unmarshal(config.Events, &events)
		views = append(views, WebhookConfigView{ID: config.ID, Name: config.Name, URL: config.URL, Events: events, Enabled: config.Enabled, CreatedAt: config.CreatedAt.Format(time.RFC3339)})
	}
	return views, nil
}
func (s *WebhookConfigService) Save(ctx context.Context, id uuid.UUID, input WebhookConfigInput) (WebhookConfigView, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.URL = strings.TrimSpace(input.URL)
	if input.Name == "" || input.URL == "" || input.Secret == "" {
		return WebhookConfigView{}, errors.New("name, URL and secret are required")
	}
	if err := security.ValidateWebhookURL(ctx, input.URL); err != nil {
		return WebhookConfigView{}, err
	}
	if id == uuid.Nil {
		id = uuid.New()
	}
	encrypted, err := security.EncryptCredentials(s.encrypter, id.String(), map[string]string{"secret": input.Secret})
	if err != nil {
		return WebhookConfigView{}, err
	}
	events, err := json.Marshal(input.Events)
	if err != nil {
		return WebhookConfigView{}, err
	}
	config := model.WebhookConfig{ID: id, Name: input.Name, URL: input.URL, Secret: encrypted, Events: events, Enabled: input.Enabled}
	if err := s.db.WithContext(ctx).Save(&config).Error; err != nil {
		return WebhookConfigView{}, err
	}
	return WebhookConfigView{ID: config.ID, Name: config.Name, URL: config.URL, Events: input.Events, Enabled: config.Enabled, CreatedAt: config.CreatedAt.Format(time.RFC3339)}, nil
}
func (s *WebhookConfigService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.db.WithContext(ctx).Delete(&model.WebhookConfig{}, "id = ?", id).Error
}
