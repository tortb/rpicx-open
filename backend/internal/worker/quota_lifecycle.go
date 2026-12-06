package worker

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

const TaskQuotaReset = "quota:reset"

type QuotaLifecycleWorker struct {
	db  *gorm.DB
	now func() time.Time
}

func NewQuotaLifecycleWorker(db *gorm.DB) (*QuotaLifecycleWorker, error) {
	if db == nil {
		return nil, errors.New("quota lifecycle database is required")
	}
	return &QuotaLifecycleWorker{db: db, now: func() time.Time { return time.Now().UTC() }}, nil
}
func (w *QuotaLifecycleWorker) Reset(ctx context.Context) error {
	now := w.now()
	return w.db.WithContext(ctx).Exec("UPDATE users SET daily_upload_count = 0, monthly_traffic_bytes = 0, updated_at = ? WHERE daily_upload_count > 0 OR monthly_traffic_bytes > 0", now).Error
}
