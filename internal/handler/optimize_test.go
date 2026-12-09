package handler

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/DulanDev/GoImager/internal/config"
)

func postOptimize(t *testing.T, srv *Server, imgBytes []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := multipartWithFields(t, imgBytes, fields)
	req := httptest.NewRequest(http.MethodPost, "/optimize", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	NewRouter(srv, srv.Cfg).ServeHTTP(rec, req)
	return rec
}

func assertOptimizeResponse(t *testing.T, rec *httptest.ResponseRecorder, wantCT string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != wantCT {
		t.Fatalf("Content-Type = %q, want %q", ct, wantCT)
	}
	for _, h := range []string{"X-Original-Size", "X-Optimized-Size", "X-Reduction-Percent"} {
		if rec.Header().Get(h) == "" {
			t.Fatalf("missing %s header", h)
		}
	}
}

func halfTransparentImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, color.NRGBA{R: 200, G: 30, B: 30, A: 255})
			} else {
				img.Set(x, y, color.NRGBA{})
			}
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func convertTo(t *testing.T, srv *Server, format string) []byte {
	t.Helper()
	rec := postMultipart(t, srv, "/convert", map[string]string{"format": format})
	if rec.Code != http.StatusOK {
		t.Fatalf("convert to %s: status = %d (body %s)", format, rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func TestOptimizeWithoutFormatKeepsPNGTransparency(t *testing.T) {
	srv := newTestServer(config.Config{})
	rec := postOptimize(t, srv, encodePNG(t, halfTransparentImage(40, 40)), nil)
	assertOptimizeResponse(t, rec, "image/png")

	out, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("body is not a decodable PNG: %v", err)
	}
	if _, _, _, a := out.At(39, 0).RGBA(); a != 0 {
		t.Fatalf("pixel (39,0) alpha = %d, want 0", a)
	}
	if _, _, _, a := out.At(0, 0).RGBA(); a != 0xffff {
		t.Fatalf("pixel (0,0) alpha = %d, want opaque", a)
	}
}

func TestOptimizeWithoutFormatKeepsInputFormat(t *testing.T) {
	src := halfTransparentImage(40, 40)
	cases := []struct {
		name   string
		encode func(*bytes.Buffer) error
		wantCT string
		decode func([]byte) error
	}{
		{
			"gif",
			func(b *bytes.Buffer) error { return gif.Encode(b, src, nil) },
			"image/gif",
			func(d []byte) error { _, err := gif.Decode(bytes.NewReader(d)); return err },
		},
		{
			"jpeg",
			func(b *bytes.Buffer) error { return jpeg.Encode(b, src, nil) },
			"image/jpeg",
			func(d []byte) error { _, err := jpeg.Decode(bytes.NewReader(d)); return err },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := new(bytes.Buffer)
			if err := tc.encode(buf); err != nil {
				t.Fatal(err)
			}
			rec := postOptimize(t, newTestServer(config.Config{}), buf.Bytes(), nil)
			assertOptimizeResponse(t, rec, tc.wantCT)
			if err := tc.decode(rec.Body.Bytes()); err != nil {
				t.Fatalf("body does not decode as %s: %v", tc.name, err)
			}
		})
	}
}

func TestOptimizeWithoutFormatKeepsWebP(t *testing.T) {
	if _, err := exec.LookPath("cwebp"); err != nil {
		t.Skip("cwebp not installed")
	}
	srv := newTestServer(config.Config{Optimizer: config.Optimizer{CwebpPath: "cwebp"}})
	webp := convertTo(t, srv, "webp")

	rec := postOptimize(t, srv, webp, nil)
	assertOptimizeResponse(t, rec, "image/webp")
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
		t.Fatal("body is not a RIFF/WebP file")
	}
}

func TestOptimizeExplicitFormatOverridesInput(t *testing.T) {
	srv := newTestServer(config.Config{})
	rec := postOptimize(t, srv, encodePNG(t, halfTransparentImage(40, 40)), map[string]string{"format": "jpeg"})
	assertOptimizeResponse(t, rec, "image/jpeg")
	if _, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes())); err != nil {
		t.Fatalf("body is not a decodable JPEG: %v", err)
	}
}
