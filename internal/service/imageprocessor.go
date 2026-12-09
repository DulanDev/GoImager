package service

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/DulanDev/GoImager/internal/config"
	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const MaxDimCap = 100000

var ErrUnsupportedFormat = errors.New("unsupported format")

func SupportedFormats() []string {
	return []string{"jpeg", "png", "webp", "gif", "avif"}
}

func NormalizeFormat(f string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "", "jpeg", "jpg":
		return "jpeg", nil
	case "png":
		return "png", nil
	case "webp":
		return "webp", nil
	case "gif":
		return "gif", nil
	case "avif":
		return "avif", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, f)
	}
}

func ContentType(format string) string {
	switch format {
	case "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "webp":
		return "image/webp"
	case "gif":
		return "image/gif"
	case "avif":
		return "image/avif"
	}
	return "application/octet-stream"
}

type ErrInvalid struct {
	Code    string
	Message string
}

func (e *ErrInvalid) Error() string { return e.Message }

func Decode(src io.Reader) (image.Image, string, error) {
	var buf bytes.Buffer
	img, format, err := image.Decode(io.TeeReader(src, &buf))
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}

func ResizeImage(src io.Reader, width, height int, mode, format string, quality int, cfg config.Optimizer) ([]byte, string, error) {
	if width < 0 || height < 0 {
		return nil, "", &ErrInvalid{Code: "INVALID_DIMENSIONS", Message: "width and height must be >= 0"}
	}
	if width == 0 && height == 0 {
		return nil, "", &ErrInvalid{Code: "INVALID_DIMENSIONS", Message: "at least one of width or height must be non-zero"}
	}
	quality = clampQuality(quality)

	img, inFormat, err := Decode(src)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_IMAGE", Message: fmt.Sprintf("could not decode image: %v", err)}
	}

	outFormat, err := outputFormat(format, inFormat)
	if err != nil {
		return nil, "", err
	}

	bounds := img.Bounds()
	if bounds.Dx() > MaxDimCap || bounds.Dy() > MaxDimCap {
		return nil, "", &ErrInvalid{Code: "INVALID_DIMENSIONS", Message: "source image exceeds max dimension"}
	}

	if width > 0 {
		width = min(width, MaxDimCap)
	}
	if height > 0 {
		height = min(height, MaxDimCap)
	}

	var out image.Image
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "", "fit":
		out = imaging.Fit(img, width, height, imaging.Lanczos)
	case "fill":
		out = imaging.Fill(img, width, height, imaging.Center, imaging.Lanczos)
	case "stretch":
		out = imaging.Resize(img, width, height, imaging.Lanczos)
	default:
		return nil, "", &ErrInvalid{Code: "INVALID_MODE", Message: "mode must be fit, fill or stretch"}
	}

	return Encode(out, outFormat, quality, cfg)
}

func outputFormat(requested, inFormat string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		requested = inFormat
	}
	f, err := NormalizeFormat(requested)
	if err != nil {
		return "", &ErrInvalid{Code: "INVALID_FORMAT", Message: err.Error()}
	}
	return f, nil
}

func ConvertImage(src io.Reader, format string, quality int, cfg config.Optimizer) ([]byte, string, error) {
	fmtArg, err := NormalizeFormat(format)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_FORMAT", Message: err.Error()}
	}
	quality = clampQuality(quality)

	img, _, err := Decode(src)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_IMAGE", Message: fmt.Sprintf("could not decode image: %v", err)}
	}
	return Encode(img, fmtArg, quality, cfg)
}

func Encode(img image.Image, format string, quality int, cfg config.Optimizer) ([]byte, string, error) {
	buf := new(bytes.Buffer)
	switch format {
	case "jpeg":
		if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", err
		}
	case "png":
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(buf, img); err != nil {
			return nil, "", err
		}
	case "gif":
		if err := gif.Encode(buf, img, &gif.Options{NumColors: 256}); err != nil {
			return nil, "", err
		}
	case "webp":
		if !toolExists(cfg.CwebpPath) {
			return Encode(img, "jpeg", quality, cfg)
		}
		return encodeWebp(img, quality, cfg)
	case "avif":
		if !toolExists(cfg.AvifPath) {
			return Encode(img, "jpeg", quality, cfg)
		}
		return encodeAvif(img, quality, cfg)
	default:
		return nil, "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, format)
	}
	return buf.Bytes(), ContentType(format), nil
}

func encodeWebp(img image.Image, quality int, cfg config.Optimizer) ([]byte, string, error) {
	pngBuf := new(bytes.Buffer)
	if err := png.Encode(pngBuf, img); err != nil {
		return nil, "", err
	}
	cmd := exec.Command(cfg.CwebpPath, "-quiet", "-q", strconv.Itoa(quality), "-o", "-", "--", "-")
	cmd.Stdin = pngBuf
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("cwebp failed: %w: %s", err, errBuf.String())
	}
	return out.Bytes(), ContentType("webp"), nil
}

func encodeAvif(img image.Image, quality int, cfg config.Optimizer) ([]byte, string, error) {
	inFile, err := os.CreateTemp("", "goimager-avif-*.png")
	if err != nil {
		return nil, "", err
	}
	defer os.Remove(inFile.Name())
	inFile.Close()
	if err := pngEncodeFile(inFile.Name(), img); err != nil {
		return nil, "", err
	}
	outFile, err := os.CreateTemp("", "goimager-avif-*.avif")
	if err != nil {
		return nil, "", err
	}
	defer os.Remove(outFile.Name())
	outFile.Close()

	cmd := exec.Command(cfg.AvifPath, "-q", strconv.Itoa(quality), "-s", "6", "-o", outFile.Name(), inFile.Name())
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, "", fmt.Errorf("avifenc failed: %w: %s", err, errBuf.String())
	}
	data, err := os.ReadFile(outFile.Name())
	if err != nil {
		return nil, "", err
	}
	return data, ContentType("avif"), nil
}

func pngEncodeFile(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(f, img)
}

const fallbackMaxFileSizeMB = 20

func MaxFileSizeBytes(configuredMB int) int64 {
	if configuredMB <= 0 {
		configuredMB = fallbackMaxFileSizeMB
	}
	return int64(configuredMB) << 20
}

const fallbackQuality = 85

func EffectiveQuality(requested, configured int) int {
	if validQuality(requested) {
		return requested
	}
	if validQuality(configured) {
		return configured
	}
	return fallbackQuality
}

func validQuality(q int) bool {
	return q >= 1 && q <= 100
}

func clampQuality(q int) int {
	return EffectiveQuality(q, fallbackQuality)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func Thumbnail(src io.Reader, width, height int, format string, quality int, cfg config.Optimizer) ([]byte, string, error) {
	if width <= 0 || height <= 0 {
		return nil, "", &ErrInvalid{Code: "INVALID_DIMENSIONS", Message: "width and height must be positive"}
	}
	if width > MaxDimCap || height > MaxDimCap {
		return nil, "", &ErrInvalid{Code: "INVALID_DIMENSIONS", Message: "thumbnail dimensions exceed cap"}
	}
	quality = clampQuality(quality)

	img, inFormat, err := Decode(src)
	if err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_IMAGE", Message: fmt.Sprintf("could not decode image: %v", err)}
	}

	fmtArg := format
	if strings.TrimSpace(fmtArg) == "" {
		fmtArg = "webp"
	}
	if fmtArg, err = NormalizeFormat(fmtArg); err != nil {
		return nil, "", &ErrInvalid{Code: "INVALID_FORMAT", Message: err.Error()}
	}

	out := imaging.Fill(img, width, height, imaging.Center, imaging.Lanczos)
	_ = inFormat
	return Encode(out, fmtArg, quality, cfg)
}
