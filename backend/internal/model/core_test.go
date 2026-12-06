package model

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

func TestCoreTableNames(t *testing.T) {
	cases := map[string]interface{}{
		"users":           User{},
		"assets":          Asset{},
		"media_metadata":  MediaMetadata{},
		"storage_configs": StorageConfig{},
	}
	for expected, value := range cases {
		if got := value.(interface{ TableName() string }).TableName(); got != expected {
			t.Fatalf("table name = %q, want %q", got, expected)
		}
	}
}

func TestCoreModelFields(t *testing.T) {
	asset := Asset{ID: uuid.New(), UserID: uuid.New(), StorageConfigID: uuid.New(), MediaType: "image", Status: "pending"}
	if asset.MediaType != "image" || asset.Status != "pending" {
		t.Fatal("asset defaults/fields are not usable")
	}
	if (User{}).RefererPolicy != nil {
		t.Fatal("unexpected referer policy value")
	}
	_ = datatypes.JSON([]byte(`{"iso":100}`))
}
