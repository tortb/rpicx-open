package worker

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestVipsProcessorRequiresBinary(t *testing.T) {
	if _, err := NewVipsImageProcessor("definitely-missing-vips", 0); err == nil {
		t.Fatal("expected missing binary error")
	}
}
func TestVipsAVIFErrorIsExplicit(t *testing.T) {
	processor := &VipsImageProcessor{Binary: "definitely-missing-vips", Timeout: time.Second}
	if _, err := processor.EncodeAVIF(context.Background(), []byte("bad")); err == nil || !strings.Contains(err.Error(), "AVIF encoder unavailable") {
		t.Fatalf("err=%v", err)
	}
}
