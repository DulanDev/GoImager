package handler

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/DulanDev/GoImager/internal/config"
	"github.com/DulanDev/GoImager/internal/service"
)

type Server struct {
	Cfg         config.Config
	Log         *slog.Logger
	HTTPClient  *http.Client
	OpenAPIYAML []byte
	UIFS        fs.FS
}

func New(cfg config.Config, log *slog.Logger, openapiYAML []byte, uiFS fs.FS) *Server {
	return &Server{
		Cfg:         cfg,
		Log:         log,
		HTTPClient:  service.NewSafeHTTPClient(cfg, 20*time.Second),
		OpenAPIYAML: openapiYAML,
		UIFS:        uiFS,
	}
}

type errResp struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errResp{Error: msg, Code: code})
}

func (s *Server) parseMultipartForm(w http.ResponseWriter, r *http.Request) bool {
	maxBytes := service.MaxFileSizeBytes(s.Cfg.Server.MaxFileSizeMB)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		msg := err.Error()
		if msg == "http: POST body too large" || msg == "request body too large" {
			writeError(w, http.StatusBadRequest, "PAYLOAD_TOO_LARGE", "request body exceeds max file size")
			return false
		}
		s.Log.Warn("multipart parse failed",
			"err", msg,
			"maxBytes", maxBytes,
			"content_type", r.Header.Get("Content-Type"),
			"method", r.Method)
		writeError(w, http.StatusBadRequest, "INVALID_MULTIPART",
			"expected multipart/form-data with an image field; got "+msg)
		return false
	}
	return true
}

func formQuality(w http.ResponseWriter, r *http.Request, configured int) (int, bool) {
	v := r.FormValue("quality")
	if v == "" {
		return service.EffectiveQuality(0, configured), true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_QUALITY", "quality must be an integer 1-100")
		return 0, false
	}
	return service.EffectiveQuality(n, configured), true
}

func (s *Server) optimizerCfg() config.Optimizer {
	return s.Cfg.Optimizer
}
