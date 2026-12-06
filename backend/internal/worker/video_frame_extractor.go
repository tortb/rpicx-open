package worker

import (
	"context"
	"errors"
	"io"

	"github.com/rpicx-open/backend/internal/moderation"
)

type FFmpegFrameExtractor struct{ tools *FFmpegToolchain }

var ErrToolchainRequired = errors.New("ffmpeg toolchain is required")

func NewFFmpegFrameExtractor(tools *FFmpegToolchain) (*FFmpegFrameExtractor, error) {
	if tools == nil {
		return nil, ErrToolchainRequired
	}
	return &FFmpegFrameExtractor{tools: tools}, nil
}
func (e *FFmpegFrameExtractor) Extract(ctx context.Context, video io.Reader, intervalSeconds int) ([][]byte, error) {
	data, err := io.ReadAll(video)
	if err != nil {
		return nil, err
	}
	return e.tools.Frames(ctx, data, intervalSeconds)
}

var _ moderation.FrameExtractor = (*FFmpegFrameExtractor)(nil)
