package moderation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExternalONNXRequiresRuntimeAndModel(t *testing.T) {
	if _, err := NewExternalONNXClassifier("missing-onnx-runtime", "/missing/model.onnx", time.Second); err == nil {
		t.Fatal("expected runtime/model validation error")
	}
}
func TestExternalONNXClassifierContract(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model.onnx")
	if err := os.WriteFile(model, []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := filepath.Join(dir, "runtime")
	script := "#!/bin/sh\nprintf '{\"labels\":[\"nsfw\"],\"confidence\":0.91}'\n"
	if err := os.WriteFile(runtime, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	classifier, err := NewExternalONNXClassifier(runtime, model, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	labels, confidence, err := classifier.Predict(context.Background(), []byte("image"))
	if err != nil || len(labels) != 1 || labels[0] != "nsfw" || confidence != 0.91 {
		t.Fatalf("labels=%v confidence=%v err=%v", labels, confidence, err)
	}
	if strings.Contains(string(labels[0]), "model") {
		t.Fatal("unexpected output")
	}
}
