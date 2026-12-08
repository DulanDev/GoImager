package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strconv"
	"testing"

	"github.com/DulanDev/GoImager/internal/config"
)

func noisyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(1))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255})
		}
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func serveSource(t *testing.T, body []byte) string {
	t.Helper()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(body)
	}))
	t.Cleanup(src.Close)
	return src.URL
}

func getProcess(t *testing.T, srv *Server, srcURL, query string) *httptest.ResponseRecorder {
	t.Helper()
	u, err := url.Parse(srcURL)
	if err != nil {
		t.Fatal(err)
	}
	srv.Cfg.Allowed = []string{u.Hostname()}
	srv.HTTPClient = &http.Client{}
	target := "/process?src=" + url.QueryEscape(srcURL)
	if query != "" {
		target += "&" + query
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	NewRouter(srv, srv.Cfg).ServeHTTP(rec, req)
	return rec
}

func TestProcessOutOfRangeQuality(t *testing.T) {
	src := serveSource(t, rawPNGBytes(t, 40, 40))
	for _, q := range []string{"150", "0", "-5"} {
		t.Run("jpeg/q="+q, func(t *testing.T) {
			srv := newTestServer(config.Config{})
			assertJPEGResponse(t, getProcess(t, srv, src, "format=jpeg&q="+q))
		})
		t.Run("webp/q="+q, func(t *testing.T) {
			if _, err := exec.LookPath("cwebp"); err != nil {
				t.Skip("cwebp not installed")
			}
			srv := newTestServer(config.Config{Optimizer: config.Optimizer{CwebpPath: "cwebp"}})
			rec := getProcess(t, srv, src, "format=webp&q="+q)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "image/webp" {
				t.Fatalf("Content-Type = %q, want image/webp", ct)
			}
			if !bytes.HasPrefix(rec.Body.Bytes(), []byte("RIFF")) {
				t.Fatal("body is not a RIFF/WebP file")
			}
		})
	}
}

func TestProcessDefaultQuality(t *testing.T) {
	src := serveSource(t, noisyPNG(t, 64, 64))
	jpegAt := func(t *testing.T, defaultQ int, query string) []byte {
		t.Helper()
		srv := newTestServer(config.Config{Quality: config.Quality{Default: defaultQ}})
		rec := getProcess(t, srv, src, "format=jpeg"+query)
		assertJPEGResponse(t, rec)
		return rec.Body.Bytes()
	}

	t.Run("absent q uses the configured default", func(t *testing.T) {
		got := jpegAt(t, 10, "")
		if !bytes.Equal(got, jpegAt(t, 10, "&q=10")) {
			t.Fatal("no-q output differs from q=10 output")
		}
		if bytes.Equal(got, jpegAt(t, 10, "&q=85")) {
			t.Fatal("no-q output matches q=85; configured default ignored")
		}
	})
	t.Run("out-of-range q uses the configured default", func(t *testing.T) {
		if !bytes.Equal(jpegAt(t, 10, "&q=150"), jpegAt(t, 10, "&q=10")) {
			t.Fatal("q=150 output differs from the configured default q=10")
		}
	})
	t.Run("out-of-range configured default falls back to 85", func(t *testing.T) {
		for _, def := range []int{0, 150} {
			if !bytes.Equal(jpegAt(t, def, ""), jpegAt(t, def, "&q=85")) {
				t.Fatalf("default %d: no-q output differs from q=85", def)
			}
		}
	})
}

func TestUploadQualityRule(t *testing.T) {
	convertAt := func(t *testing.T, defaultQ int, quality string) *httptest.ResponseRecorder {
		t.Helper()
		srv := newTestServer(config.Config{Quality: config.Quality{Default: defaultQ}})
		return postMultipart(t, srv, "/convert", map[string]string{"format": "jpeg", "quality": quality})
	}

	t.Run("out-of-range quality uses the configured default", func(t *testing.T) {
		got := convertAt(t, 10, "150")
		assertJPEGResponse(t, got)
		if !bytes.Equal(got.Body.Bytes(), convertAt(t, 10, "10").Body.Bytes()) {
			t.Fatal("quality=150 output differs from the configured default quality=10")
		}
	})
	for _, endpoint := range []string{"/resize", "/convert", "/thumbnail", "/optimize"} {
		t.Run("non-integer quality is 400 INVALID_QUALITY on "+endpoint, func(t *testing.T) {
			srv := newTestServer(config.Config{})
			rec := postMultipart(t, srv, endpoint, map[string]string{"width": "20", "height": "20", "format": "jpeg", "quality": "high"})
			assertErrorCode(t, rec, http.StatusBadRequest, "INVALID_QUALITY")
		})
	}
}

func assertErrorCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v (%s)", err, rec.Body.String())
	}
	if body.Code != code {
		t.Fatalf("code = %q, want %q", body.Code, code)
	}
}

func serveSizedSource(t *testing.T, size int, withLength bool) string {
	t.Helper()
	body := make([]byte, size)
	copy(body, rawPNGBytes(t, 4, 4))
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		if withLength {
			w.Header().Set("Content-Length", strconv.Itoa(size))
		} else {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(src.Close)
	return src.URL
}

func transferLabel(withLength bool) string {
	if withLength {
		return "content-length"
	}
	return "chunked"
}

func TestProcessSourceSizeLimit(t *testing.T) {
	t.Run("zero max_file_size_mb accepts a few hundred KB", func(t *testing.T) {
		img := noisyPNG(t, 300, 300)
		if len(img) < 200<<10 {
			t.Fatalf("source is only %d bytes, want a few hundred KB", len(img))
		}
		srv := newTestServer(config.Config{Server: config.Server{MaxFileSizeMB: 0}})
		assertJPEGResponse(t, getProcess(t, srv, serveSource(t, img), "format=jpeg"))
	})

	cases := []struct {
		name  string
		mb    int
		limit int
	}{
		{"configured 1 MB", 1, 1 << 20},
		{"zero falls back to 20 MB", 0, 20 << 20},
		{"negative falls back to 20 MB", -3, 20 << 20},
	}
	for _, tc := range cases {
		for _, withLength := range []bool{true, false} {
			t.Run("one byte over "+tc.name+"/"+transferLabel(withLength)+" is SRC_TOO_LARGE", func(t *testing.T) {
				srv := newTestServer(config.Config{Server: config.Server{MaxFileSizeMB: tc.mb}})
				rec := getProcess(t, srv, serveSizedSource(t, tc.limit+1, withLength), "format=jpeg")
				assertErrorCode(t, rec, http.StatusBadRequest, "SRC_TOO_LARGE")
			})
		}
	}
	for _, withLength := range []bool{true, false} {
		t.Run("exactly the limit is accepted/"+transferLabel(withLength), func(t *testing.T) {
			srv := newTestServer(config.Config{Server: config.Server{MaxFileSizeMB: 1}})
			assertJPEGResponse(t, getProcess(t, srv, serveSizedSource(t, 1<<20, withLength), "format=jpeg"))
		})
	}
}
