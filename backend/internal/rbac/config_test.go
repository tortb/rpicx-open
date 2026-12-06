package rbac

import (
	"testing"

	"github.com/google/uuid"
)

func TestDeleteRequiresDatabase(t *testing.T) {
	if _, err := NewService(nil); err == nil {
		t.Fatal("expected database error")
	}
	_ = uuid.Nil
}
