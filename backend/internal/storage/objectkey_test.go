package storage

import (
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in      string
		wantErr bool
	}{
		{"photo.jpg", false},
		{"my photo (1).jpeg", false},
		{"../../etc/passwd", true},
		{`..\..\evil.exe`, true},
		{"", true},
		{"  ", true},
		{"...", true},
		{strings.Repeat("a", 300) + ".png", true},
	}
	for _, c := range cases {
		if _, err := SanitizeFilename(c.in); (err != nil) != c.wantErr {
			t.Errorf("SanitizeFilename(%q) error = %v, wantErr = %v", c.in, err, c.wantErr)
		}
	}
}

func TestSanitizeExtension(t *testing.T) {
	cases := map[string]string{
		"photo.JPG": "jpg",
		"a.tar.gz":  "gz",
		"noext":     "",
		"x.PnG":     "png",
		"b.${IFS}":  "",
		"c.b'a'd":   "",
	}
	for in, want := range cases {
		if got := SanitizeExtension(in); got != want {
			t.Errorf("SanitizeExtension(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGenerateObjectKey(t *testing.T) {
	key, err := GenerateObjectKey("my-project", "avatar.jpg", "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(key, "/")
	if len(parts) != 4 {
		t.Fatalf("unexpected key format: %q", key)
	}
	if parts[0] != "my-project" {
		t.Errorf("first segment should be project slug, got %q", parts[0])
	}
	if len(parts[3]) != 36 {
		t.Errorf("last segment should be 32-hex + ext, got %q", parts[3])
	}
	if !strings.HasSuffix(parts[3], ".jpg") {
		t.Errorf("should keep .jpg extension, got %q", parts[3])
	}
	// 两次生成应不同（防覆盖）
	key2, _ := GenerateObjectKey("my-project", "avatar.jpg", "image/jpeg")
	if key == key2 {
		t.Error("object keys must be unique")
	}
}

func TestGenerateObjectKeyIgnoresUserExtension(t *testing.T) {
	key, err := GenerateObjectKey("my-project", "probe.php", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(key, ".png") || strings.Contains(key, ".php") {
		t.Fatalf("extension must come from MIME, got %q", key)
	}
	key, err = GenerateObjectKey("my-project", "probe.phtml", "video/mp4")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(key, ".mp4") || strings.Contains(key, ".phtml") {
		t.Fatalf("extension must come from MIME, got %q", key)
	}
}

func TestObjectKeyExtension(t *testing.T) {
	cases := map[string]string{
		"image/jpeg":         ".jpg",
		"image/png":          ".png",
		"image/gif":          ".gif",
		"image/heic":         ".heic",
		"image/webp":         ".webp",
		"video/mp4":          ".mp4",
		"video/quicktime":    ".mov",
		"video/webm":         ".webm",
		"text/html":          "",
		"application/x-php":  "",
		"image/png; charset": ".png",
	}
	for in, want := range cases {
		if got := ObjectKeyExtension(in); got != want {
			t.Errorf("ObjectKeyExtension(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGenerateObjectKeyRejectsUnsafeInput(t *testing.T) {
	if _, err := GenerateObjectKey("bad slug!", "a.jpg", "image/jpeg"); err == nil {
		t.Error("expected invalid slug error")
	}
	if _, err := GenerateObjectKey("ok-slug", "../evil.jpg", "image/jpeg"); err == nil {
		t.Error("expected invalid filename error")
	}
}
