package worker

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestQuotaLifecycleResetsUsage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE users (id BLOB PRIMARY KEY, daily_upload_count INTEGER, monthly_traffic_bytes INTEGER, updated_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users (id, daily_upload_count, monthly_traffic_bytes) VALUES (x'01', 3, 100)`).Error; err != nil {
		t.Fatal(err)
	}
	worker, err := NewQuotaLifecycleWorker(db)
	if err != nil {
		t.Fatal(err)
	}
	worker.now = func() time.Time { return time.Date(2026, 7, 30, 0, 0, 0, 0, time.UTC) }
	if err := worker.Reset(context.Background()); err != nil {
		t.Fatal(err)
	}
	var count, traffic int64
	if err := db.Raw(`SELECT daily_upload_count, monthly_traffic_bytes FROM users WHERE id = x'01'`).Row().Scan(&count, &traffic); err != nil {
		t.Fatal(err)
	}
	if count != 0 || traffic != 0 {
		t.Fatalf("count=%d traffic=%d", count, traffic)
	}
}
