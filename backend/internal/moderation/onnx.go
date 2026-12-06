package moderation

import (
	"context"
	"errors"
	"io"
)

type ONNXClassifier interface {
	Predict(ctx context.Context, content []byte) (labels []string, confidence float64, err error)
}
type LocalONNXProvider struct {
	classifier ONNXClassifier
	threshold  float64
}

func NewLocalONNXProvider(classifier ONNXClassifier, threshold float64) (*LocalONNXProvider, error) {
	if classifier == nil {
		return nil, errors.New("ONNX classifier is required")
	}
	if threshold <= 0 || threshold > 1 {
		threshold = 0.8
	}
	return &LocalONNXProvider{classifier: classifier, threshold: threshold}, nil
}
func (p *LocalONNXProvider) Name() string { return "local-onnx" }
func (p *LocalONNXProvider) Classify(ctx context.Context, content io.Reader, _ string) (Result, error) {
	data, err := io.ReadAll(content)
	if err != nil {
		return Result{}, err
	}
	labels, confidence, err := p.classifier.Predict(ctx, data)
	if err != nil {
		return Result{}, err
	}
	decision := DecisionApproved
	if confidence >= p.threshold && containsUnsafe(labels) {
		decision = DecisionBlocked
	} else if containsUnsafe(labels) {
		decision = DecisionReview
	}
	return Result{Decision: decision, Labels: labels, Confidence: confidence, Provider: p.Name()}, nil
}
func containsUnsafe(labels []string) bool {
	for _, label := range labels {
		if label == "nsfw" || label == "violence" || label == "illegal" {
			return true
		}
	}
	return false
}
