package worker

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestFFmpegFrameExtractorReturnsRealFrames(t *testing.T) {
	tools, err := NewFFmpegToolchain("ffprobe", "ffmpeg", 30*time.Second)
	if err != nil {
		t.Skip(err)
	}
	video, err := exec.Command(tools.FFmpegPath, "-threads", "1", "-f", "lavfi", "-i", "color=c=blue:s=32x24:d=1.2", "-an", "-c:v", "mpeg4", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
	if err != nil {
		t.Skipf("fixture generation unavailable: %v", err)
	}
	extractor, err := NewFFmpegFrameExtractor(tools)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := extractor.Extract(context.Background(), bytes.NewReader(video), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) == 0 || len(frames[0]) == 0 {
		t.Fatal("expected real extracted frame")
	}
}
