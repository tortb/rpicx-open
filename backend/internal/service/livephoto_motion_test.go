package service

import (
	"bytes"
	"errors"
	"testing"
)

func motionSample() []byte {
	return append([]byte{0xff, 0xd8, 0x11, 0x22, 0xff, 0xd9}, append([]byte{0, 0, 0, 0, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, []byte("video")...)...)
}
func TestSplitMotionPhoto(t *testing.T) {
	parts, err := SplitMotionPhoto(motionSample())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(parts.Cover, []byte{0xff, 0xd8, 0x11, 0x22, 0xff, 0xd9}) || !bytes.Contains(parts.Video, []byte("ftyp")) {
		t.Fatalf("parts invalid: cover=%v video=%v", parts.Cover, parts.Video)
	}
}
func TestSplitMotionPhotoRejectsInvalidData(t *testing.T) {
	_, err := SplitMotionPhoto([]byte("not jpeg"))
	if !errors.Is(err, ErrInvalidMotionPhoto) {
		t.Fatalf("error = %v", err)
	}
}
