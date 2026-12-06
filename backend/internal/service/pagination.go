package service

import (
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ApplyCursor adds a cursor-based filter to a GORM query that is ordered by created_at DESC.
// The cursor is a UUID of the last item's ID from the previous page.
func ApplyCursor(db *gorm.DB, cursor string) (*gorm.DB, error) {
	if cursor == "" {
		return db, nil
	}
	id, err := uuid.Parse(cursor)
	if err != nil {
		return nil, fmt.Errorf("invalid cursor: %w", err)
	}
	return db.Where("created_at < (SELECT created_at FROM "+db.Statement.Table+" WHERE id = ?)", id), nil
}

// ClampLimit normalizes a limit value to the range [1, 100], defaulting to 20.
func ClampLimit(limit int) int {
	if limit < 1 || limit > 100 {
		return 20
	}
	return limit
}
