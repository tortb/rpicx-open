package worker

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestFFmpegRealProbe(t *testing.T) {
	tools, err := NewFFmpegToolchain("ffprobe", "ffmpeg", 30*time.Second)
	if err != nil {
		t.Skip(err)
	}
	command := exec.Command(tools.FFmpegPath, "-threads", "1", "-f", "lavfi", "-i", "color=c=blue:s=32x24:d=0.2", "-t", "0.2", "-c:v", "mpeg4", "-an", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1")
	video, err := command.Output()
	if err != nil {
		t.Skipf("ffmpeg fixture generation unavailable: %v", err)
	}
	metadata, err := tools.Probe(context.Background(), video)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Width != 32 || metadata.Height != 24 || metadata.DurationMS <= 0 {
		t.Fatalf("metadata=%+v", metadata)
	}
	thumb, err := tools.Thumbnail(context.Background(), video)
	if err != nil || len(thumb) == 0 {
		t.Fatalf("thumbnail err=%v size=%d", err, len(thumb))
	}
	hls, err := tools.HLS(context.Background(), video)
	if err != nil || len(hls) < 2 {
		t.Fatalf("hls err=%v files=%d", err, len(hls))
	}
}
