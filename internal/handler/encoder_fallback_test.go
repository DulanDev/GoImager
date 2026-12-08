package handler

import (
	"bytes"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"testing"

	"github.com/DulanDev/GoImager/internal/config"
)

func assertJPEGResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("Content-Type = %q, want image/jpeg", ct)
	}
	if _, err := jpeg.Decode(bytes.NewReader(rec.Body.Bytes())); err != nil {
		t.Fatalf("body is not a decodable JPEG: %v", err)
	}
}

func postMultipart(t *testing.T, srv *Server, path string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := multipartWithFields(t, rawPNGBytes(t, 40, 40), fields)
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	NewRouter(srv, srv.Cfg).ServeHTTP(rec, req)
	return rec
}

func requestProcessFromStubOrigin(t *testing.T, srv *Server, format string) *httptest.ResponseRecorder {
	t.Helper()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(rawPNGBytes(t, 40, 40))
	}))
	t.Cleanup(src.Close)
	u, err := url.Parse(src.URL)
	if err != nil {
		t.Fatal(err)
	}
	srv.Cfg.Allowed = []string{u.Hostname()}
	srv.Cfg.Server.MaxFileSizeMB = 20
	srv.HTTPClient = &http.Client{}
	target := "/process?w=20&h=20&src=" + url.QueryEscape(src.URL)
	if format != "" {
		target += "&format=" + format
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	NewRouter(srv, srv.Cfg).ServeHTTP(rec, req)
	return rec
}

func requestEndpoint(t *testing.T, srv *Server, endpoint, format string) *httptest.ResponseRecorder {
	t.Helper()
	switch endpoint {
	case "/process":
		return requestProcessFromStubOrigin(t, srv, format)
	case "/resize", "/thumbnail":
		return postMultipart(t, srv, endpoint, map[string]string{"width": "20", "height": "20", "format": format})
	default:
		return postMultipart(t, srv, endpoint, map[string]string{"format": format})
	}
}

func TestMissingEncoderFallsBackToJPEG(t *testing.T) {
	endpoints := []string{"/resize", "/convert", "/thumbnail", "/process", "/optimize"}
	encoders := []struct {
		format string
		cfg    func(path string) config.Optimizer
	}{
		{"webp", func(p string) config.Optimizer { return config.Optimizer{CwebpPath: p} }},
		{"avif", func(p string) config.Optimizer { return config.Optimizer{AvifPath: p} }},
	}
	paths := map[string]string{"missing binary": "/no/such/encoder", "empty path": ""}

	for _, ep := range endpoints {
		for _, enc := range encoders {
			for name, path := range paths {
				t.Run(ep+"/"+enc.format+"/"+name, func(t *testing.T) {
					srv := newTestServer(config.Config{Optimizer: enc.cfg(path)})
					assertJPEGResponse(t, requestEndpoint(t, srv, ep, enc.format))
				})
			}
		}
	}
}

func TestFailingEncoderIsServerError(t *testing.T) {
	failing, err := exec.LookPath("false")
	if err != nil {
		t.Skip("false not on PATH")
	}
	srv := newTestServer(config.Config{Optimizer: config.Optimizer{CwebpPath: failing}})
	rec := postMultipart(t, srv, "/convert", map[string]string{"format": "webp"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body %s)", rec.Code, rec.Body.String())
	}
}

func TestThumbnailDefaultFormat(t *testing.T) {
	t.Run("webp when cwebp is on PATH", func(t *testing.T) {
		if _, err := exec.LookPath("cwebp"); err != nil {
			t.Skip("cwebp not installed")
		}
		srv := newTestServer(config.Config{Optimizer: config.Optimizer{CwebpPath: "cwebp"}})
		rec := postMultipart(t, srv, "/thumbnail", map[string]string{"width": "20", "height": "20"})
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
	t.Run("jpeg when cwebp is missing", func(t *testing.T) {
		srv := newTestServer(config.Config{Optimizer: config.Optimizer{CwebpPath: "/no/such/cwebp"}})
		rec := postMultipart(t, srv, "/thumbnail", map[string]string{"width": "20", "height": "20"})
		assertJPEGResponse(t, rec)
	})
}
