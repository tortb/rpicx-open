package moderation

import (
	"context"
	"io"
	"strings"
	"testing"
)

type fakeExtractor struct{ frames [][]byte }

func (f fakeExtractor) Extract(context.Context, io.Reader, int) ([][]byte, error) {
	return f.frames, nil
}

type reviewProvider struct{}

func (reviewProvider) Name() string { return "fake" }
func (reviewProvider) Classify(_ context.Context, content io.Reader, _ string) (Result, error) {
	data, _ := io.ReadAll(content)
	if strings.Contains(string(data), "bad") {
		return Result{Decision: DecisionBlocked, Labels: []string{"nsfw"}, Provider: "fake"}, nil
	}
	return Result{Decision: DecisionApproved, Provider: "fake"}, nil
}
func TestFrameModeratorStopsOnBlocked(t *testing.T) {
	moderator, err := NewFrameModerator(fakeExtractor{frames: [][]byte{[]byte("ok"), []byte("bad")}}, reviewProvider{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := moderator.Review(context.Background(), strings.NewReader("video"), 5)
	if err != nil || result.Decision != DecisionBlocked {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
func TestSensitiveMatcher(t *testing.T) {
	matcher := NewSensitiveMatcher([]string{"违规", "secret"})
	matches := matcher.Match("这是违规内容和SECRET")
	if len(matches) != 2 {
		t.Fatalf("matches=%v", matches)
	}
	if ReviewOCR("clean", matcher) != DecisionApproved || ReviewOCR("has secret", matcher) != DecisionReview {
		t.Fatal("OCR decision mismatch")
	}
}
