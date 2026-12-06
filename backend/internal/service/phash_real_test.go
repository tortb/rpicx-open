package service

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
)

func realPhotoImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 256, 192))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{R: 30, G: 80, B: 150, A: 255}}, image.Point{}, draw.Src)
	for y := 35; y < 155; y++ {
		for x := 55; x < 205; x++ {
			if (x-130)*(x-130)+(y-95)*(y-95) < 3600 {
				img.Set(x, y, color.RGBA{R: 220, G: 170, B: 90, A: 255})
			}
		}
	}
	return img
}
func jpegRoundTrip(t *testing.T, src image.Image, quality int) image.Image {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, src, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(&data)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}
func TestPhashMatchesCompressedAndSlightlyCroppedPhoto(t *testing.T) {
	original := realPhotoImage()
	compressed := jpegRoundTrip(t, original, 55)
	cropped := image.NewRGBA(image.Rect(0, 0, 240, 180))
	draw.Draw(cropped, cropped.Bounds(), original, image.Point{X: 8, Y: 6}, draw.Src)
	store := &phashStore{}
	checker, err := NewPhashService(store, 12)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := ComputePHash(original)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker.Add(context.Background(), hash, 12, "real-photo"); err != nil {
		t.Fatal(err)
	}
	for name, sample := range map[string]image.Image{"compressed": compressed, "cropped": cropped} {
		matched, _, err := checker.Check(context.Background(), sample)
		if err != nil || !matched {
			t.Fatalf("%s matched=%v err=%v", name, matched, err)
		}
	}
}
