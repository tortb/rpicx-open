package moderation

import (
	"context"
	"strings"
	"testing"
)

type fakeClassifier struct {
	labels     []string
	confidence float64
}

func (f fakeClassifier) Predict(context.Context, []byte) ([]string, float64, error) {
	return f.labels, f.confidence, nil
}
func TestLocalONNXDecisions(t *testing.T) {
	provider, err := NewLocalONNXProvider(fakeClassifier{labels: []string{"nsfw"}, confidence: .95}, .8)
	if err != nil {
		t.Fatal(err)
	}
	result, err := provider.Classify(context.Background(), strings.NewReader("image"), "image/jpeg")
	if err != nil || result.Decision != DecisionBlocked {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
func TestProviderSwitch(t *testing.T) {
	local, _ := NewLocalONNXProvider(fakeClassifier{}, .8)
	service, err := NewService([]Provider{local}, "local-onnx")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetActive("missing"); err == nil {
		t.Fatal("expected missing provider error")
	}
}
func TestAliyunClassifyReturnsReview(t *testing.T) {
	provider, err := NewAliyunProvider(AliyunProviderConfig{
		AccessKeyID:     "test-key",
		AccessKeySecret: "test-secret",
		Region:          "cn-shanghai",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := provider.Classify(context.Background(), strings.NewReader("image"), "image/jpeg")
	if err != nil || result.Provider != "aliyun" || result.Decision != DecisionReview {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
func TestAliyunSupportsURLAndVideoURL(t *testing.T) {
	provider, err := NewAliyunProvider(AliyunProviderConfig{
		AccessKeyID:     "test-key",
		AccessKeySecret: "test-secret",
		Region:          "cn-shanghai",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := interface{}(provider).(URLClassifier); !ok {
		t.Fatal("AliyunProvider should implement URLClassifier")
	}
	if _, ok := interface{}(provider).(VideoURLClassifier); !ok {
		t.Fatal("AliyunProvider should implement VideoURLClassifier")
	}
}
func TestRiskLevelToDecision(t *testing.T) {
	tests := []struct {
		level    string
		expected Decision
	}{
		{"high", DecisionBlocked},
		{"medium", DecisionReview},
		{"low", DecisionApproved},
		{"none", DecisionApproved},
		{"", DecisionReview},
	}
	for _, tt := range tests {
		if got := RiskLevelToDecision(tt.level); got != tt.expected {
			t.Errorf("RiskLevelToDecision(%q) = %v, want %v", tt.level, got, tt.expected)
		}
	}
}
