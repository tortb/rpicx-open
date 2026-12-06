package service

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestGORMPhashStorePostgres(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	store := NewGORMPhashStore(db)
	item := &model.PhashBlacklist{ID: uuid.New(), Hash: "0011223344556677", Distance: 8, Reason: "integration"}
	if err := store.Add(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	items, err := store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, candidate := range items {
		if candidate.ID == item.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("inserted blacklist entry not found")
	}
	if err := store.Delete(context.Background(), item.ID); err != nil {
		t.Fatal(err)
	}
}
