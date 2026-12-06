package upload

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/textproto"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/security"
)

func jpegMagicSample() []byte { return []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'} }
func TestUploadRejectsSpoofedExecutable(t *testing.T) {
	service := newUploadService(t, &testStore{}, &testEngine{})
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader("MZ executable")}, &multipart.FileHeader{Filename: "photo.jpg", Size: 12, Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("err=%v", err)
	}
}
func TestUploadRejectsSVG(t *testing.T) {
	service := newUploadService(t, &testStore{}, &testEngine{})
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader("<svg xmlns='http://www.w3.org/2000/svg'></svg>")}, &multipart.FileHeader{Filename: "icon.svg", Size: 49, Header: textproto.MIMEHeader{"Content-Type": []string{"image/svg+xml"}}})
	if !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("err=%v", err)
	}
}
func TestUploadRejectsActiveContentFilename(t *testing.T) {
	service := newUploadService(t, &testStore{}, &testEngine{})
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(string(png))}, &multipart.FileHeader{Filename: "dshprobe.phtml", Size: int64(len(png)), Header: textproto.MIMEHeader{"Content-Type": []string{"image/png"}}})
	if !errors.Is(err, ErrUnsupportedMedia) {
		t.Fatalf("err=%v", err)
	}
}

func TestSanitizedFilenameIsStored(t *testing.T) {
	store, engine := &testStore{}, &testEngine{}
	service := newUploadService(t, store, engine)
	_, err := service.Upload(context.Background(), uuid.New(), closeReader{strings.NewReader(string(jpegMagicSample()))}, &multipart.FileHeader{Filename: "../photo.jpg", Size: 10, Header: textproto.MIMEHeader{"Content-Type": []string{"image/jpeg"}}})
	if err != nil || store.created == nil || store.created.OriginalName != "photo.jpg" {
		t.Fatalf("asset=%+v err=%v", store.created, err)
	}
}

var _ io.Reader
var _ = security.ErrInvalidFile
