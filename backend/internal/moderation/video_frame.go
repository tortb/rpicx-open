package moderation

import (
	"bytes"
	"context"
	"errors"
	"io"
)

type FrameExtractor interface {
	Extract(ctx context.Context, video io.Reader, intervalSeconds int) ([][]byte, error)
}
type FrameModerator struct {
	extractor FrameExtractor
	provider  Provider
}

func NewFrameModerator(extractor FrameExtractor, provider Provider) (*FrameModerator, error) {
	if extractor == nil || provider == nil {
		return nil, errors.New("frame moderation dependencies are required")
	}
	return &FrameModerator{extractor: extractor, provider: provider}, nil
}
func (m *FrameModerator) Review(ctx context.Context, video io.Reader, intervalSeconds int) (Result, error) {
	frames, err := m.extractor.Extract(ctx, video, intervalSeconds)
	if err != nil {
		return Result{}, err
	}
	return m.reviewFrames(ctx, frames, nil, nil)
}
func (m *FrameModerator) ReviewWithOCR(ctx context.Context, video io.Reader, intervalSeconds int, ocr OCRProvider, matcher *SensitiveMatcher) (Result, error) {
	if ocr == nil || matcher == nil {
		return m.Review(ctx, video, intervalSeconds)
	}
	data, err := io.ReadAll(video)
	if err != nil {
		return Result{}, err
	}
	frames, err := m.extractor.Extract(ctx, bytes.NewReader(data), intervalSeconds)
	if err != nil {
		return Result{}, err
	}
	return m.reviewFrames(ctx, frames, ocr, matcher)
}
func (m *FrameModerator) reviewFrames(ctx context.Context, frames [][]byte, ocr OCRProvider, matcher *SensitiveMatcher) (Result, error) {
	final := Result{Decision: DecisionApproved, Provider: m.provider.Name()}
	for _, frame := range frames {
		result, err := m.provider.Classify(ctx, bytes.NewReader(frame), "image/jpeg")
		if err != nil {
			return Result{}, err
		}
		if ocr != nil && matcher != nil {
			text, ocrErr := ocr.ExtractText(frame)
			if ocrErr != nil {
				return Result{}, ocrErr
			}
			if ReviewOCR(text, matcher) == DecisionReview && result.Decision == DecisionApproved {
				result.Decision = DecisionReview
				result.Labels = append(result.Labels, matcher.Match(text)...)
				result.Provider = m.provider.Name() + "+ocr"
			}
		}
		if result.Decision == DecisionBlocked {
			return result, nil
		}
		if result.Decision == DecisionReview {
			final = result
		}
	}
	return final, nil
}
