package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type FFmpegToolchain struct {
	FFprobePath string
	FFmpegPath  string
	Timeout     time.Duration
}

func NewFFmpegToolchain(ffprobePath, ffmpegPath string, timeout time.Duration) (*FFmpegToolchain, error) {
	if strings.TrimSpace(ffprobePath) == "" {
		ffprobePath = "ffprobe"
	}
	if strings.TrimSpace(ffmpegPath) == "" {
		ffmpegPath = "ffmpeg"
	}
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	if _, err := exec.LookPath(ffprobePath); err != nil {
		return nil, fmt.Errorf("ffprobe unavailable: %w", err)
	}
	if _, err := exec.LookPath(ffmpegPath); err != nil {
		return nil, fmt.Errorf("ffmpeg unavailable: %w", err)
	}
	return &FFmpegToolchain{FFprobePath: ffprobePath, FFmpegPath: ffmpegPath, Timeout: timeout}, nil
}

type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
	} `json:"streams"`
}

func (t *FFmpegToolchain) Probe(ctx context.Context, input []byte) (VideoMetadata, error) {
	data, err := t.run(ctx, t.FFprobePath, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", "pipe:0", input)
	if err != nil {
		return VideoMetadata{}, fmt.Errorf("ffprobe: %w", err)
	}
	var result ffprobeOutput
	if err := json.Unmarshal(data, &result); err != nil {
		return VideoMetadata{}, fmt.Errorf("decode ffprobe output: %w", err)
	}
	metadata := VideoMetadata{}
	if result.Format.Duration != "" {
		seconds, err := strconv.ParseFloat(result.Format.Duration, 64)
		if err == nil {
			metadata.DurationMS = int64(seconds * 1000)
		}
	}
	for _, stream := range result.Streams {
		if stream.CodecType == "video" {
			metadata.Width, metadata.Height, metadata.Codec, metadata.FrameRate = stream.Width, stream.Height, stream.CodecName, stream.AvgFrameRate
			break
		}
	}
	return metadata, nil
}

func (t *FFmpegToolchain) Thumbnail(ctx context.Context, input []byte) ([]byte, error) {
	return t.run(ctx, t.FFmpegPath, "-i", "pipe:0", "-frames:v", "1", "-f", "image2", "-c:v", "mjpeg", "pipe:1", input)
}
func (t *FFmpegToolchain) Frames(ctx context.Context, input []byte, intervalSeconds int) ([][]byte, error) {
	if intervalSeconds <= 0 {
		intervalSeconds = 5
	}
	directory, err := os.MkdirTemp("", "rpicx-frames-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	inputPath := filepath.Join(directory, "source.mp4")
	if err := os.WriteFile(inputPath, input, 0o600); err != nil {
		return nil, err
	}
	pattern := filepath.Join(directory, "frame-%04d.jpg")
	if _, err := t.run(ctx, t.FFmpegPath, "-i", inputPath, "-vf", fmt.Sprintf("fps=1/%d", intervalSeconds), "-q:v", "3", pattern); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	frames := make([][]byte, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "frame-") {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(directory, entry.Name()))
		if readErr != nil {
			return nil, readErr
		}
		if len(data) > 0 {
			frames = append(frames, data)
		}
	}
	if len(frames) == 0 {
		return nil, errors.New("ffmpeg produced no frames")
	}
	return frames, nil
}

func (t *FFmpegToolchain) PreviewWebP(ctx context.Context, input []byte) ([]byte, error) {
	return t.run(ctx, t.FFmpegPath, "-i", "pipe:0", "-vf", "fps=10,scale='min(640\\,iw)':-2", "-an", "-loop", "0", "-f", "webp", "pipe:1", input)
}

func (t *FFmpegToolchain) Faststart(ctx context.Context, input []byte) ([]byte, error) {
	return t.run(ctx, t.FFmpegPath, "-i", "pipe:0", "-map", "0", "-c", "copy", "-movflags", "+faststart", "-f", "mp4", "pipe:1", input)
}

func (t *FFmpegToolchain) HLS(ctx context.Context, input []byte) (map[string][]byte, error) {
	directory, err := os.MkdirTemp("", "rpicx-hls-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	inputPath := filepath.Join(directory, "source")
	if err := os.WriteFile(inputPath, input, 0o600); err != nil {
		return nil, err
	}
	outputPath := filepath.Join(directory, "index.m3u8")
	if _, err := t.run(ctx, t.FFmpegPath, "-i", inputPath, "-c:v", "libx264", "-c:a", "aac", "-hls_time", "6", "-hls_playlist_type", "vod", "-hls_segment_filename", filepath.Join(directory, "segment-%03d.ts"), outputPath); err != nil {
		return nil, err
	}
	result := make(map[string][]byte)
	err = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || path == inputPath {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		result[filepath.Base(path)] = data
		return nil
	})
	return result, err
}

func (t *FFmpegToolchain) run(parent context.Context, binary string, args ...interface{}) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, t.Timeout)
	defer cancel()
	var input []byte
	commandArgs := make([]string, 0, len(args))
	for _, arg := range args {
		if data, ok := arg.([]byte); ok {
			input = data
		} else {
			commandArgs = append(commandArgs, fmt.Sprint(arg))
		}
	}
	command := exec.CommandContext(ctx, binary, commandArgs...)
	command.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
