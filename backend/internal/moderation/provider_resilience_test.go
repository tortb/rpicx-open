package moderation

import (
	"testing"
)

func TestAliyunProviderRejectsEmptyCredentials(t *testing.T) {
	_, err := NewAliyunProvider(AliyunProviderConfig{})
	if err == nil {
		t.Fatal("expected error for empty credentials")
	}
}

func TestAliyunProviderDefaults(t *testing.T) {
	provider, err := NewAliyunProvider(AliyunProviderConfig{
		AccessKeyID:     "key",
		AccessKeySecret: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if provider.imageService != "baselineCheck" {
		t.Errorf("expected default imageService baselineCheck, got %s", provider.imageService)
	}
	if provider.videoService != "videoDetection" {
		t.Errorf("expected default videoService videoDetection, got %s", provider.videoService)
	}
	if provider.Name() != "aliyun" {
		t.Errorf("expected name aliyun, got %s", provider.Name())
	}
}
