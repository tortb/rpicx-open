package worker

import "testing"

func TestProductionToolchainsAvailable(t *testing.T) {
	if _, err := NewVipsImageProcessor("vips", 0); err != nil {
		t.Skipf("vips unavailable: %v", err)
	}
	if _, err := NewFFmpegToolchain("ffprobe", "ffmpeg", 0); err != nil {
		t.Skipf("ffmpeg unavailable: %v", err)
	}
}
