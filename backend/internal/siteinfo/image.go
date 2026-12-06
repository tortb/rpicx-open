package siteinfo

import (
	"bytes"
	_ "embed"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	_ "golang.org/x/image/webp" // 注册 webp 解码器（仅解码，编码统一转 jpeg/png）
)

// 内嵌字体：Noto Sans CJK SC 的子集（仅覆盖仓库文案 + 水印默认词表 + ASCII/常用标点），
// 体积 ~400KB，随二进制分发，运行时不需要系统字体（SIL OFL 1.1，见 assets/ 下的 LICENSE）。
//
//go:embed assets/watermark-sans-subset.otf
var embeddedFont []byte

var (
	ErrUnsupportedImage = errors.New("unsupported image type")
	ErrImageTooLarge    = errors.New("image is too large")
	ErrImageDimensions  = errors.New("image dimensions out of range")
	ErrEmptyImage       = errors.New("empty image")
)

// 上传限制：资质图 ≤8MB / ≤40MP / 边长 ≤10000；二维码 ≤2MB / 边长 ≤2048。
// 先 DecodeConfig 校验尺寸再全量解码，避免"图片炸弹"。
const (
	MaxQualificationBytes  = 8 << 20
	MaxQualificationPixels = 40_000_000
	MaxQualificationSide   = 10000
	MaxQRBytes             = 2 << 20
	MaxQRSide              = 2048
	MinImageSide           = 64
)

type ImageResult struct {
	Data        []byte
	ContentType string
	Width       int
	Height      int
}

// FontLoader 解析内嵌子集字体；SITEINFO_WATERMARK_FONT 可指向完整 OTF/TTF 以覆盖任意生僻字。
type FontLoader struct {
	mu   sync.Mutex
	path string
	sfnt *sfnt.Font
}

func NewFontLoader(path string) *FontLoader { return &FontLoader{path: path} }

func (l *FontLoader) font() (*sfnt.Font, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sfnt != nil {
		return l.sfnt, nil
	}
	data := embeddedFont
	if l.path != "" {
		if b, err := os.ReadFile(l.path); err == nil {
			data = b
		}
	}
	if len(data) == 0 {
		return nil, errors.New("watermark font unavailable")
	}
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, err
	}
	l.sfnt = f
	return f, nil
}

// WatermarkRequest 描述一次资质图水印渲染。Lines 为空时由调用方提供默认文案。
type WatermarkRequest struct {
	Lines       []string
	IncludeDate bool
	Date        time.Time
}

// Watermarker 负责服务端烧录水印（不是 CSS 叠加）：对角平铺、半透明、整幅覆盖。
type Watermarker struct {
	fonts *FontLoader
}

func NewWatermarker(fontPath string) *Watermarker {
	return &Watermarker{fonts: NewFontLoader(fontPath)}
}

func sniffImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrEmptyImage
	}
	switch ct := http.DetectContentType(data); ct {
	case "image/png":
		return "png", nil
	case "image/jpeg":
		return "jpeg", nil
	case "image/webp":
		return "webp", nil
	default:
		// SVG、GIF、BMP 等一律拒绝：SVG 可携带脚本，GIF 首帧之外的内容不在水印覆盖范围。
		return "", ErrUnsupportedImage
	}
}

func decodeLimited(data []byte, maxBytes int64, maxSide, maxPixels int) (image.Image, string, error) {
	if int64(len(data)) > maxBytes {
		return nil, "", ErrImageTooLarge
	}
	format, err := sniffImage(data)
	if err != nil {
		return nil, "", err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrUnsupportedImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width < MinImageSide || cfg.Height < MinImageSide {
		return nil, "", ErrImageDimensions
	}
	if cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > maxPixels {
		return nil, "", ErrImageDimensions
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrUnsupportedImage
	}
	return img, format, nil
}

// NormalizeQRImage 校验上传的二维码图片：类型（png/jpg/webp）、大小、尺寸，
// 然后统一重编码为 PNG——顺带丢弃全部元数据（EXIF/ICC/注释等）。
func (wm *Watermarker) NormalizeQRImage(data []byte) (ImageResult, error) {
	img, _, err := decodeLimited(data, MaxQRBytes, MaxQRSide, MaxQRSide*MaxQRSide)
	if err != nil {
		return ImageResult{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ImageResult{}, err
	}
	b := img.Bounds()
	return ImageResult{Data: buf.Bytes(), ContentType: "image/png", Width: b.Dx(), Height: b.Dy()}, nil
}

// WatermarkQualification 在服务端把水印烧录进像素（对角平铺、整幅覆盖），
// 重编码后仅返回加水印的版本；原始上传字节不落盘、不保留。
func (wm *Watermarker) WatermarkQualification(data []byte, req WatermarkRequest) (ImageResult, error) {
	img, format, err := decodeLimited(data, MaxQualificationBytes, MaxQualificationSide, MaxQualificationPixels)
	if err != nil {
		return ImageResult{}, err
	}
	lines := make([]string, 0, len(req.Lines)+1)
	for _, l := range req.Lines {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return ImageResult{}, errors.New("watermark text is required")
	}
	if req.IncludeDate {
		d := req.Date
		if d.IsZero() {
			d = time.Now()
		}
		lines = append(lines, d.Format("2006-01-02"))
	}

	sfntFont, err := wm.fonts.font()
	if err != nil {
		return ImageResult{}, err
	}
	tile, err := renderWatermarkTile(sfntFont, img.Bounds(), lines)
	if err != nil {
		return ImageResult{}, err
	}
	rotated := rotateRGBA(tile, -30)
	stamped := stampTiles(img, rotated)

	var buf bytes.Buffer
	contentType := "image/png"
	switch format {
	case "jpeg":
		contentType = "image/jpeg"
		if err := jpeg.Encode(&buf, stamped, &jpeg.Options{Quality: 90}); err != nil {
			return ImageResult{}, err
		}
	case "webp":
		contentType = "image/jpeg"
		if err := jpeg.Encode(&buf, stamped, &jpeg.Options{Quality: 88}); err != nil {
			return ImageResult{}, err
		}
	default:
		if err := png.Encode(&buf, stamped); err != nil {
			return ImageResult{}, err
		}
	}
	b := stamped.Bounds()
	return ImageResult{Data: buf.Bytes(), ContentType: contentType, Width: b.Dx(), Height: b.Dy()}, nil
}

func rgbaOf(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok {
		return r
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func pickFontSize(w, h int) float64 {
	m := w
	if h < m {
		m = h
	}
	size := float64(m) / 22
	if size < 16 {
		size = 16
	}
	if size > 72 {
		size = 72
	}
	return size
}

// renderWatermarkTile 生成一块水印图：白描边 + 深色文字，浅色/深色底图都可见。
func renderWatermarkTile(sfntFont *sfnt.Font, bounds image.Rectangle, lines []string) (*image.RGBA, error) {
	size := pickFontSize(bounds.Dx(), bounds.Dy())
	face, err := opentype.NewFace(sfntFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}

	var missing []string
	sanitized := make([]string, 0, len(lines))
	var buf sfnt.Buffer
	for _, line := range lines {
		var b strings.Builder
		for _, r := range line {
			idx, err := sfntFont.GlyphIndex(&buf, r)
			if err == nil && idx != 0 {
				b.WriteRune(r)
			} else {
				missing = append(missing, string(r))
			}
		}
		if s := b.String(); s != "" {
			sanitized = append(sanitized, s)
		}
	}
	if len(sanitized) == 0 {
		return nil, errors.New("no renderable watermark glyphs")
	}

	lineHeight := face.Metrics().Height.Ceil() + 6
	maxWidth := 0
	widths := make([]int, len(sanitized))
	for i, line := range sanitized {
		w := font.MeasureString(face, line).Ceil()
		widths[i] = w
		if w > maxWidth {
			maxWidth = w
		}
	}
	padX, padY := 24, 16
	tile := image.NewRGBA(image.Rect(0, 0, maxWidth+padX*2, lineHeight*len(sanitized)+padY*2))
	halo := image.NewUniform(color.NRGBA{R: 255, G: 255, B: 255, A: 70})
	ink := image.NewUniform(color.NRGBA{R: 20, G: 20, B: 20, A: 110})
	for i, line := range sanitized {
		baseline := padY + face.Metrics().Ascent.Ceil() + i*lineHeight
		x := padX + (maxWidth-widths[i])/2
		for _, off := range []image.Point{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}} {
			d := &font.Drawer{Dst: tile, Src: halo, Face: face, Dot: fixed.P(x+off.X, baseline+off.Y)}
			d.DrawString(line)
		}
		d := &font.Drawer{Dst: tile, Src: ink, Face: face, Dot: fixed.P(x, baseline)}
		d.DrawString(line)
	}
	_ = missing // 缺字形直接跳过（内嵌子集覆盖常用字；全量字体可通过 SITEINFO_WATERMARK_FONT 覆盖）
	return tile, nil
}

// rotateRGBA 逆映射旋转（最邻近采样即可，水印本身半透明）。
func rotateRGBA(src *image.RGBA, angleDeg float64) *image.RGBA {
	rad := angleDeg * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	nw := int(math.Ceil(math.Abs(float64(w)*cos) + math.Abs(float64(h)*sin)))
	nh := int(math.Ceil(math.Abs(float64(w)*sin) + math.Abs(float64(h)*cos)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	cx, cy := float64(w)/2, float64(h)/2
	ncx, ncy := float64(nw)/2, float64(nh)/2
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			dx := float64(x) - ncx
			dy := float64(y) - ncy
			sx := dx*cos + dy*sin + cx
			sy := -dx*sin + dy*cos + cy
			if sx >= 0 && sy >= 0 && sx < float64(w) && sy < float64(h) {
				dst.Set(x, y, src.At(int(sx), int(sy)))
			}
		}
	}
	return dst
}

// stampTiles 以对角平铺方式把水印盖满整幅图片：步长小于瓦片尺寸，保证裁剪任意一块仍能看到水印。
func stampTiles(img image.Image, tile *image.RGBA) *image.RGBA {
	dst := rgbaOf(img)
	tw, th := tile.Bounds().Dx(), tile.Bounds().Dy()

	// 步进必须按"实际有墨的包围盒"而不是整块 tile 来算：tile 四周有透明留白，
	// 按 tile 尺寸步进会在行间/列间留下完全没有水印像素的空白带，裁剪就能躲开水印。
	inkMin, inkMax := tileInkBounds(tile)
	inkW := inkMax.X - inkMin.X
	inkH := inkMax.Y - inkMin.Y
	stepX := maxInt(40, inkW*7/10)
	stepY := maxInt(40, inkH*6/10)
	stagger := inkW / 2

	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	row := 0
	for y := -th; y < h+th; y += stepY {
		x0 := -tw
		if row%2 == 1 {
			x0 += stagger
		}
		for x := x0; x < w+tw; x += stepX {
			draw.DrawMask(dst, image.Rect(x, y, x+tw, y+th), tile, image.Point{}, tile, image.Point{}, draw.Over)
		}
		row++
	}
	return dst
}

// tileInkBounds 返回 tile 蒙版中不透明像素的包围盒；找不到时退化为整块 tile。
func tileInkBounds(tile *image.RGBA) (image.Point, image.Point) {
	b := tile.Bounds()
	minX, minY, maxX, maxY := b.Dx(), b.Dy(), 0, 0
	found := false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if tile.RGBAAt(x, y).A == 0 {
				continue
			}
			if x < minX {
				minX = x - b.Min.X
			}
			if y < minY {
				minY = y - b.Min.Y
			}
			if x > maxX {
				maxX = x - b.Min.X
			}
			if y > maxY {
				maxY = y - b.Min.Y
			}
			found = true
		}
	}
	if !found {
		return image.Point{}, image.Pt(b.Dx(), b.Dy())
	}
	return image.Pt(minX, minY), image.Pt(maxX+1, maxY+1)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
