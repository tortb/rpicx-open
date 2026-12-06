package service

import (
	"context"
	"image"
	"image/color"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

type phashStore struct{ items []model.PhashBlacklist }

func (s *phashStore) Add(_ context.Context, item *model.PhashBlacklist) error {
	s.items = append(s.items, *item)
	return nil
}
func (s *phashStore) List(context.Context) ([]model.PhashBlacklist, error) { return s.items, nil }
func (s *phashStore) Delete(_ context.Context, id uuid.UUID) error {
	for i, item := range s.items {
		if item.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}
func patternImage(invert bool) image.Image {
	img := image.NewGray(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			white := (x/8+y/8)%2 == 0
			if invert {
				white = !white
			}
			if white {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return img
}
func TestPhashDetectsSimilarImage(t *testing.T) {
	store := &phashStore{}
	service, err := NewPhashService(store, 8)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := ComputePHash(patternImage(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Add(context.Background(), hash, 8, "test"); err != nil {
		t.Fatal(err)
	}
	matched, _, err := service.Check(context.Background(), patternImage(false))
	if err != nil || !matched {
		t.Fatalf("matched=%v err=%v", matched, err)
	}
}
func TestPhashSeparatesInvertedImage(t *testing.T) {
	store := &phashStore{}
	service, _ := NewPhashService(store, 4)
	hash, _ := ComputePHash(patternImage(false))
	_ = service.Add(context.Background(), hash, 4, "test")
	matched, _, err := service.Check(context.Background(), patternImage(true))
	if err != nil {
		t.Fatal(err)
	}
	if matched {
		t.Fatal("inverted image unexpectedly matched")
	}
}
