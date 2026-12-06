package worker

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

func integrationJPEG() []byte {
	var out bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 9), 180, 255})
		}
	}
	_ = jpeg.Encode(&out, img, &jpeg.Options{Quality: 90})
	return out.Bytes()
}
func TestVipsRealImageOutputs(t *testing.T) {
	processor, err := NewVipsImageProcessor("vips", 30*time.Second)
	if err != nil {
		t.Skip(err)
	}
	input := integrationJPEG()
	thumb, err := processor.Thumbnail(context.Background(), input, 16)
	if err != nil {
		t.Fatal(err)
	}
	webp, err := processor.EncodeWebP(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	avif, avifErr := processor.EncodeAVIF(context.Background(), input)
	if len(thumb) == 0 || len(webp) == 0 {
		t.Fatal("vips thumbnail/webp output is empty")
	}
	if avifErr == nil && len(avif) == 0 {
		t.Fatal("vips AVIF output is empty")
	}
	if avifErr != nil {
		t.Logf("AVIF encoder unavailable in installed libheif: %v", avifErr)
	}
}
