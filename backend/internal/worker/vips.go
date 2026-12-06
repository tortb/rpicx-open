package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type VipsImageProcessor struct {
	Binary  string
	Timeout time.Duration
}

func NewVipsImageProcessor(binary string, timeout time.Duration) (*VipsImageProcessor, error) {
	if strings.TrimSpace(binary) == "" {
		binary = "vips"
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if _, err := exec.LookPath(binary); err != nil {
		return nil, fmt.Errorf("vips unavailable: %w", err)
	}
	return &VipsImageProcessor{Binary: binary, Timeout: timeout}, nil
}

func (p *VipsImageProcessor) Thumbnail(ctx context.Context, input []byte, width int) ([]byte, error) {
	if width <= 0 {
		width = 300
	}
	return p.run(ctx, input, "thumbnail", width, "jpg[Q=85]")
}
func (p *VipsImageProcessor) EncodeWebP(ctx context.Context, input []byte) ([]byte, error) {
	return p.run(ctx, input, "copy", 0, "webp[Q=85]")
}
func (p *VipsImageProcessor) EncodeAVIF(ctx context.Context, input []byte) ([]byte, error) {
	data, err := p.run(ctx, input, "copy", 0, "heif[compression=av1]")
	if err != nil {
		return nil, fmt.Errorf("AVIF encoder unavailable: %w", err)
	}
	return data, nil
}

// ConvertJPEG 把任意 vips 可解码输入（HEIC/HEIF 等）归一化为 JPEG：
// 用于 Go 标准库解码（blurhash/尺寸）与 EXIF 提取（libvips 复制元数据到输出）。
func (p *VipsImageProcessor) ConvertJPEG(ctx context.Context, input []byte) ([]byte, error) {
	return p.run(ctx, input, "copy", 0, "jpeg[Q=88,interlace=true]")
}

func (p *VipsImageProcessor) run(parent context.Context, input []byte, operation string, width int, outputSuffix string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, p.Timeout)
	defer cancel()
	directory, err := os.MkdirTemp("", "rpicx-vips-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	source := filepath.Join(directory, "source.jpg")
	output := filepath.Join(directory, "output."+outputSuffix[:strings.IndexByte(outputSuffix, '[')])
	if err := os.WriteFile(source, input, 0o600); err != nil {
		return nil, err
	}
	args := []string{operation, source, output}
	if operation == "thumbnail" {
		args = []string{operation, source, output, fmt.Sprint(width)}
	}
	cmd := exec.CommandContext(ctx, p.Binary, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("vips %s: %w: %s", operation, err, strings.TrimSpace(stderr.String()))
	}
	data, err := os.ReadFile(output)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("vips produced empty output")
	}
	return data, nil
}
