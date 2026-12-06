package siteinfo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// gradientRGBA 生成测试底图：横向红、纵向绿的渐变，保证水印像素与底色差异可检测。
func gradientRGBA(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 255 / w),
				G: uint8(y * 255 / h),
				B: 128,
				A: 255,
			})
		}
	}
	return img
}

func mustEncodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func mustEncodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func mustDecode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode image: %v", err)
	}
	return img
}

// changedPixels 统计两图在 [rect] 内 RGBA 有差异的像素数与总像素数（rect 为空表示整幅）。
func changedPixels(a, b image.Image, r image.Rectangle) (changed, total int) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			total++
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				changed++
			}
		}
	}
	return changed, total
}

// withPNGTextChunk 在 IHDR 之后插入一个 tEXt 块（合法 PNG 元数据），
// 用于验证重编码路径会丢弃输入的全部元数据。
func withPNGTextChunk(t *testing.T, data []byte, keyword, text string) []byte {
	t.Helper()
	if len(data) < 8+12 {
		t.Fatal("unexpected png layout")
	}
	ihdrLen := int(binary.BigEndian.Uint32(data[8:12]))
	insertAt := 8 + 12 + ihdrLen

	payload := append([]byte(keyword), 0)
	payload = append(payload, []byte(text)...)

	var chunk bytes.Buffer
	if err := binary.Write(&chunk, binary.BigEndian, uint32(len(payload))); err != nil {
		t.Fatal(err)
	}
	chunk.WriteString("tEXt")
	chunk.Write(payload)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte("tEXt"))
	_, _ = crc.Write(payload)
	if err := binary.Write(&chunk, binary.BigEndian, crc.Sum32()); err != nil {
		t.Fatal(err)
	}

	out := make([]byte, 0, len(data)+chunk.Len())
	out = append(out, data[:insertAt]...)
	out = append(out, chunk.Bytes()...)
	out = append(out, data[insertAt:]...)
	return out
}

// TestWatermarkQualificationCoversWholeImage 验证水印是"烧录进像素"的整幅覆盖：
// 输出与输入不同、尺寸不变，整体改动像素 ≥5%，且四角与中心 5 个 80x80 窗口内都有改动
// （任何裁剪区域都无法躲开水印）。
func TestWatermarkQualificationCoversWholeImage(t *testing.T) {
	const w, h = 640, 480
	src := mustEncodePNG(t, gradientRGBA(w, h))
	wm := NewWatermarker("")

	result, err := wm.WatermarkQualification(src, WatermarkRequest{
		Lines: []string{"仅供 example.com 展示使用", "For display on example.com only"},
	})
	if err != nil {
		t.Fatalf("WatermarkQualification: %v", err)
	}
	if result.ContentType != "image/png" {
		t.Fatalf("ContentType = %q, want image/png", result.ContentType)
	}
	if result.Width != w || result.Height != h {
		t.Fatalf("dims = %dx%d, want %dx%d", result.Width, result.Height, w, h)
	}
	if bytes.Equal(result.Data, src) {
		t.Fatal("输出与输入字节相同：水印未烧录")
	}

	in := mustDecode(t, src)
	out := mustDecode(t, result.Data)
	if out.Bounds().Dx() != w || out.Bounds().Dy() != h {
		t.Fatalf("output dims = %v", out.Bounds())
	}

	changed, total := changedPixels(in, out, out.Bounds())
	if changed*100 < total*5 {
		t.Fatalf("整体改动像素过少：%d/%d (%.2f%%)，要求 ≥5%%", changed, total, float64(changed)*100/float64(total))
	}

	windows := []struct {
		name string
		rect image.Rectangle
	}{
		{"左上", image.Rect(0, 0, 80, 80)},
		{"右上", image.Rect(w-80, 0, w, 80)},
		{"左下", image.Rect(0, h-80, 80, h)},
		{"右下", image.Rect(w-80, h-80, w, h)},
		{"中心", image.Rect(w/2-40, h/2-40, w/2+40, h/2+40)},
	}
	for _, win := range windows {
		c, _ := changedPixels(in, out, win.rect)
		if c == 0 {
			t.Fatalf("%s 窗口内没有任何水印像素：裁剪该区域即可绕开水印", win.name)
		}
	}
}

// TestWatermarkQualificationRendersChinese 验证内嵌字体子集能渲染中文文案
// （"仅供 example.com 展示使用"）；不校验字形，只要求像素确实被改动。
func TestWatermarkQualificationRendersChinese(t *testing.T) {
	src := mustEncodePNG(t, gradientRGBA(320, 240))
	wm := NewWatermarker("")

	result, err := wm.WatermarkQualification(src, WatermarkRequest{
		Lines: []string{"仅供 example.com 展示使用"},
	})
	if err != nil {
		t.Fatalf("中文字符水印渲染失败（字体子集可能缺失字形）: %v", err)
	}
	in := mustDecode(t, src)
	out := mustDecode(t, result.Data)
	changed, total := changedPixels(in, out, out.Bounds())
	if changed == 0 {
		t.Fatalf("中文水印未产生任何像素改动 (%d/%d)", changed, total)
	}
}

// JPEG 输入应按 JPEG 重编码输出，同样带水印且尺寸不变。
func TestWatermarkQualificationJPEG(t *testing.T) {
	src := mustEncodeJPEG(t, gradientRGBA(400, 300))
	wm := NewWatermarker("")

	result, err := wm.WatermarkQualification(src, WatermarkRequest{Lines: []string{"For display on example.com only"}})
	if err != nil {
		t.Fatalf("WatermarkQualification(jpeg): %v", err)
	}
	if result.ContentType != "image/jpeg" {
		t.Fatalf("ContentType = %q, want image/jpeg", result.ContentType)
	}
	if result.Width != 400 || result.Height != 300 {
		t.Fatalf("dims = %dx%d", result.Width, result.Height)
	}
	in := mustDecode(t, src)
	out := mustDecode(t, result.Data)
	if changed, _ := changedPixels(in, out, out.Bounds()); changed == 0 {
		t.Fatal("JPEG 水印未产生像素改动")
	}
}

// 超过资质图 8MB 上限时必须短路返回 ErrImageTooLarge（不尝试解码图片炸弹）。
func TestWatermarkQualificationRejectsOversizeInput(t *testing.T) {
	wm := NewWatermarker("")
	_, err := wm.WatermarkQualification(make([]byte, MaxQualificationBytes+1), WatermarkRequest{Lines: []string{"x"}})
	if !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("err = %v, want ErrImageTooLarge", err)
	}
}

// TestNormalizeQRImageRejects 覆盖二维码上传的类型/尺寸/体积限制：
// SVG（可携带脚本）、GIF（多帧不受控）、过小/过大尺寸、超限体积都必须拒绝。
func TestNormalizeQRImageRejects(t *testing.T) {
	wm := NewWatermarker("")
	cases := []struct {
		name    string
		data    []byte
		wantErr error
	}{
		{
			name:    "SVG 拒绝",
			data:    []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="200"><rect width="200" height="200"/></svg>`),
			wantErr: ErrUnsupportedImage,
		},
		{
			name:    "GIF 拒绝",
			data:    append([]byte("GIF89a"), make([]byte, 64)...),
			wantErr: ErrUnsupportedImage,
		},
		{
			name:    "小于最小边长 32x32",
			data:    mustEncodePNG(t, gradientRGBA(32, 32)),
			wantErr: ErrImageDimensions,
		},
		{
			name:    "边长超过 2048 (2049x10)",
			data:    mustEncodePNG(t, gradientRGBA(2049, 10)),
			wantErr: ErrImageDimensions,
		},
		{
			name:    "超过 2MB 体积",
			data:    make([]byte, MaxQRBytes+1),
			wantErr: ErrImageTooLarge,
		},
		{
			name:    "空数据",
			data:    nil,
			wantErr: ErrEmptyImage,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := wm.NormalizeQRImage(tc.data)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NormalizeQRImage err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// TestNormalizeQRImageAcceptAndStripMetadata 验证合法二维码图被接受、尺寸保留、
// 并统一重编码为 PNG（输入中的 tEXt 元数据被丢弃）。
func TestNormalizeQRImageAcceptAndStripMetadata(t *testing.T) {
	wm := NewWatermarker("")
	src := withPNGTextChunk(t, mustEncodePNG(t, gradientRGBA(200, 200)), "Comment", "secret metadata")

	result, err := wm.NormalizeQRImage(src)
	if err != nil {
		t.Fatalf("NormalizeQRImage: %v", err)
	}
	if result.ContentType != "image/png" {
		t.Fatalf("ContentType = %q, want image/png", result.ContentType)
	}
	if result.Width != 200 || result.Height != 200 {
		t.Fatalf("dims = %dx%d, want 200x200", result.Width, result.Height)
	}
	out := mustDecode(t, result.Data)
	if out.Bounds().Dx() != 200 || out.Bounds().Dy() != 200 {
		t.Fatalf("output dims = %v", out.Bounds())
	}
	if bytes.Equal(result.Data, src) {
		t.Fatal("输出未重编码：输入元数据未被剥离")
	}
	if bytes.Contains(result.Data, []byte("secret metadata")) {
		t.Fatal("输出中残留输入元数据")
	}
}
