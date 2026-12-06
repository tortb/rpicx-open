package security

import (
	"context"
	"testing"
)

func TestValidateWebhookURLRejectsPrivateAndReservedAddresses(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1/hook",
		"http://10.0.0.1/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/hook",
		"http://localhost/hook",
	} {
		if err := ValidateWebhookURL(context.Background(), raw); err == nil {
			t.Errorf("expected %s to be rejected", raw)
		}
	}
}

func TestValidateWebhookURLRejectsInvalidSchemeAndCredentials(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "ftp://example.com/hook", "https://user:pass@example.com/hook"} {
		if err := ValidateWebhookURL(context.Background(), raw); err == nil {
			t.Errorf("expected %s to be rejected", raw)
		}
	}
}
