package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"gorm.io/gorm"
)

type WebhookConfigLoader struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewWebhookConfigLoader(db *gorm.DB, encrypter *security.Encrypter) (*WebhookConfigLoader, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("webhook loader dependencies are required")
	}
	return &WebhookConfigLoader{db: db, encrypter: encrypter}, nil
}
func (l *WebhookConfigLoader) Load(ctx context.Context) ([]Webhook, error) {
	var configs []model.WebhookConfig
	if err := l.db.WithContext(ctx).Where("enabled = true").Find(&configs).Error; err != nil {
		return nil, err
	}
	hooks := make([]Webhook, 0, len(configs))
	for _, config := range configs {
		credentials, err := security.DecryptCredentials(l.encrypter, config.ID.String(), config.Secret)
		if err != nil {
			return nil, err
		}
		var events []string
		_ = json.Unmarshal(config.Events, &events)
		hooks = append(hooks, Webhook{URL: config.URL, Secret: credentials["secret"], Enabled: config.Enabled})
	}
	return hooks, nil
}
