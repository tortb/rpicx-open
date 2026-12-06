package security

import (
	"errors"
	"testing"
)

func TestValidateMediaFileRequiresMagicBytes(t *testing.T) {
	if _, err := ValidateMediaFile("photo.jpg", "image/jpeg", []byte("not an image")); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("err=%v", err)
	}
}
func TestValidateMediaFileSanitizesFilename(t *testing.T) {
	info, err := ValidateMediaFile("../photos\\holiday.jpg", "image/jpeg", []byte{0xff, 0xd8, 0xff, 0x00})
	if err != nil {
		t.Fatal(err)
	}
	if info.Filename != "holiday.jpg" {
		t.Fatalf("filename=%q", info.Filename)
	}
}
func TestValidateMediaFileRejectsSVG(t *testing.T) {
	if _, err := ValidateMediaFile("icon.svg", "image/svg+xml", []byte("<svg></svg>")); !errors.Is(err, ErrSVGRejected) {
		t.Fatalf("err=%v", err)
	}
}
func TestValidateMediaFileRejectsActiveContentExtensions(t *testing.T) {
	data := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	for _, name := range []string{"probe.php", "probe.phtml", "..%2f..%2fprobe.php", "probe.sh", "probe.html"} {
		if _, err := ValidateMediaFile(name, "image/png", data); !errors.Is(err, ErrInvalidFile) {
			t.Errorf("ValidateMediaFile(%q) err=%v, want ErrInvalidFile", name, err)
		}
	}
	// 危险前缀但最终扩展名安全时仍允许；Object Key 的扩展名由 MIME 决定。
	if info, err := ValidateMediaFile("probe.php.png", "image/png", data); err != nil || info.MIMEType != "image/png" {
		t.Fatalf("probe.php.png info=%+v err=%v", info, err)
	}
}

func TestValidateMediaFileDetectsPNGRegardlessOfDeclaration(t *testing.T) {
	data := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	info, err := ValidateMediaFile("file.bin", "application/octet-stream", data)
	if err != nil || info.MIMEType != "image/png" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
}
