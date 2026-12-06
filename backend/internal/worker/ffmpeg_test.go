package worker

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestFFmpegToolchainRequiresBinaries(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		t.Skip("ffmpeg is installed; unavailable-binary guard is not applicable")
	}
	if _, err := NewFFmpegToolchain("ffprobe", "ffmpeg", time.Second); err == nil {
		t.Fatal("expected missing ffmpeg toolchain error")
	}
}

func TestFFmpegToolchainIntegration(t *testing.T) {
	ffprobe := os.Getenv("FFPROBE_BIN")
	ffmpeg := os.Getenv("FFMPEG_BIN")
	if ffprobe == "" || ffmpeg == "" {
		t.Skip("set FFPROBE_BIN and FFMPEG_BIN to run ffmpeg integration tests")
	}
	toolchain, err := NewFFmpegToolchain(ffprobe, ffmpeg, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	input := []byte(nil)
	if _, err := toolchain.Probe(context.Background(), input); err == nil {
		t.Fatal("expected invalid empty video input error")
	}
}
