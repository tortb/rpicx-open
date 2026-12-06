package moderation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type ExternalONNXClassifier struct {
	binary, model string
	timeout       time.Duration
}
type externalONNXOutput struct {
	Labels     []string `json:"labels"`
	Confidence float64  `json:"confidence"`
}

func NewExternalONNXClassifier(binary, model string, timeout time.Duration) (*ExternalONNXClassifier, error) {
	binary = strings.TrimSpace(binary)
	model = strings.TrimSpace(model)
	if binary == "" || model == "" {
		return nil, errors.New("ONNX runtime binary and model are required")
	}
	path, err := exec.LookPath(binary)
	if err != nil {
		return nil, fmt.Errorf("ONNX runtime unavailable: %w", err)
	}
	info, err := os.Stat(model)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("ONNX model unavailable: %w", err)
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &ExternalONNXClassifier{binary: path, model: model, timeout: timeout}, nil
}
func (c *ExternalONNXClassifier) Predict(parent context.Context, content []byte) ([]string, float64, error) {
	directory, err := os.MkdirTemp("", "rpicx-onnx-")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(directory)
	input := filepath.Join(directory, "input.bin")
	if err := os.WriteFile(input, content, 0o600); err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, c.binary, c.model, input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, fmt.Errorf("ONNX runtime failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var output externalONNXOutput
	if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
		return nil, 0, fmt.Errorf("decode ONNX output: %w", err)
	}
	return output.Labels, output.Confidence, nil
}

var _ ONNXClassifier = (*ExternalONNXClassifier)(nil)
