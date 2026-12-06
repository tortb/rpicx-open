package audit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeRedactsSecretFields(t *testing.T) {
	cases := []string{
		"password", "Password", "current_password", "api_key", "apiKey", "access_key_id",
		"AccessKeySecret", "token", "refresh_token", "authorization", "cookie", "secret",
		"private_key", "otp", "totp", "verification_code", "credentials",
	}
	for _, key := range cases {
		raw := map[string]interface{}{key: "super-secret-value"}
		out, err := jsonValue(raw)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if strings.Contains(string(out), "super-secret-value") {
			t.Fatalf("key %q leaked: %s", key, out)
		}
	}
}

func TestSanitizeKeepsNonSecretLookalikeKeys(t *testing.T) {
	// photo / task / sort_key 这类字段不应被误判成凭据
	raw := map[string]interface{}{
		"photo_url":  "https://cdn/x.jpg",
		"task_name":  "resize",
		"public_key": "-----BEGIN PUBLIC KEY-----",
		"status":     "ok",
	}
	out, err := jsonValue(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "resize") || !strings.Contains(string(out), "https://cdn/x.jpg") {
		t.Fatalf("over-redacted: %s", out)
	}
}

func TestSanitizeMasksSecretsInsideFreeText(t *testing.T) {
	raw := map[string]interface{}{
		"note":       "rotate key LTAI5tABCDEFGHIJKLMNOP and id 110101199001010000 phone 13800000000",
		"auth":       "sk-abcdef123456",
		"pem":        "-----BEGIN RSA PRIVATE KEY-----\nMIIEow...",
		"request_id": "abc-123",
	}
	out, err := jsonValue(raw)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, leak := range []string{"LTAI5tABCDEFGHIJKLMNOP", "110101199001010000", "13800000000", "MIIEow", "sk-abcdef123456"} {
		if strings.Contains(s, leak) {
			t.Fatalf("leaked %q in %s", leak, s)
		}
	}
	if !strings.Contains(s, "abc-123") {
		t.Fatalf("lost benign field: %s", s)
	}
}

func TestSanitizeTruncatesOversizedDetail(t *testing.T) {
	out, err := jsonValue(map[string]interface{}{"blob": strings.Repeat("a", 40000)})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > maxDetailBytes+512 {
		t.Fatalf("detail not capped: %d bytes", len(out))
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if decoded["truncated"] != true {
		t.Fatalf("expected truncated marker, got %s", out)
	}
}

func TestSanitizeHandlesNestedAndCycles(t *testing.T) {
	deep := map[string]interface{}{"a": map[string]interface{}{"b": map[string]interface{}{"password": "x"}}}
	out, err := jsonValue(deep)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"x"`) {
		t.Fatalf("nested secret leaked: %s", out)
	}
	list := map[string]interface{}{"items": []interface{}{map[string]interface{}{"token": "y"}, "keep"}}
	out2, err := jsonValue(list)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out2), `"y"`) || !strings.Contains(string(out2), "keep") {
		t.Fatalf("array sanitization wrong: %s", out2)
	}
}
