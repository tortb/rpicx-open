package admin

import (
	"context"
	"encoding/json"
	"testing"
)

func TestValidateFeatureConfigRejectsUnknownProvider(t *testing.T) {
	err := validateFeatureConfig(context.Background(), "auth.sms", true, json.RawMessage(`{"provider":"unknown","sign_name":"s","template_id":"t"}`), nil)
	if err == nil {
		t.Fatal("want error for unsupported sms provider, got nil")
	}
}

func TestValidateFeatureConfigAllowsDisabledWithoutCredentials(t *testing.T) {
	if err := validateFeatureConfig(context.Background(), "auth.sms", false, json.RawMessage(`{}`), nil); err != nil {
		t.Fatalf("disabled config should be saved without credentials, got %v", err)
	}
}
