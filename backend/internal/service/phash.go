package service

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"
	"sort"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

var ErrBlacklisted = errors.New("image matches phash blacklist")

type PhashBlacklistStore interface {
	Add(ctx context.Context, item *model.PhashBlacklist) error
	List(ctx context.Context) ([]model.PhashBlacklist, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
type PhashService struct {
	store     PhashBlacklistStore
	threshold int
}

func NewPhashService(store PhashBlacklistStore, threshold int) (*PhashService, error) {
	if store == nil {
		return nil, errors.New("phash store is required")
	}
	if threshold < 0 || threshold > 64 {
		threshold = 8
	}
	return &PhashService{store: store, threshold: threshold}, nil
}
func (s *PhashService) Check(ctx context.Context, img image.Image) (bool, uint64, error) {
	hash, err := ComputePHash(img)
	if err != nil {
		return false, 0, err
	}
	items, err := s.store.List(ctx)
	if err != nil {
		return false, hash, err
	}
	for _, item := range items {
		candidate, err := parseHash(item.Hash)
		if err != nil {
			continue
		}
		limit := item.Distance
		if limit <= 0 {
			limit = s.threshold
		}
		if bitsOnes(hash^candidate) <= limit {
			return true, hash, nil
		}
	}
	return false, hash, nil
}
func (s *PhashService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.store.Delete(ctx, id)
}

func (s *PhashService) Add(ctx context.Context, hash uint64, distance int, reason string) error {
	if distance < 0 || distance > 64 {
		return errors.New("invalid phash distance")
	}
	return s.store.Add(ctx, &model.PhashBlacklist{ID: uuid.New(), Hash: formatHash(hash), Distance: distance, Reason: reason})
}
func ComputePHash(img image.Image) (uint64, error) {
	if img == nil {
		return 0, errors.New("image is required")
	}
	const n = 32
	values := make([]float64, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			r, g, b, _ := img.At(img.Bounds().Min.X+x*img.Bounds().Dx()/n, img.Bounds().Min.Y+y*img.Bounds().Dy()/n).RGBA()
			values[y*n+x] = 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
		}
	}
	coeffs := make([]float64, 64)
	for u := 0; u < 8; u++ {
		for v := 0; v < 8; v++ {
			sum := 0.0
			for y := 0; y < n; y++ {
				for x := 0; x < n; x++ {
					sum += values[y*n+x] * math.Cos(float64(2*x+1)*float64(u)*math.Pi/(2*n)) * math.Cos(float64(2*y+1)*float64(v)*math.Pi/(2*n))
				}
			}
			coeffs[u*8+v] = sum
		}
	}
	sorted := append([]float64(nil), coeffs[1:]...)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	var hash uint64
	for i, coeff := range coeffs {
		if i != 0 && coeff > median {
			hash |= uint64(1) << uint(63-i)
		}
	}
	return hash, nil
}
func bitsOnes(value uint64) int { return bits.OnesCount64(value) }
func formatHash(value uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], value)
	return fmt.Sprintf("%x", buf[:])
}
func parseHash(value string) (uint64, error) {
	data, err := hex.DecodeString(value)
	if err != nil || len(data) != 8 {
		return 0, errors.New("invalid hash")
	}
	return binary.BigEndian.Uint64(data), nil
}
