package handler

import (
	"net/http"

	"github.com/DulanDev/GoImager/internal/service"
)

func (s *Server) Convert(w http.ResponseWriter, r *http.Request) {
	if !s.parseMultipartForm(w, r) {
		return
	}

	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MISSING_IMAGE", "image field is required")
		return
	}
	defer file.Close()

	format := r.FormValue("format")
	if format == "" {
		writeError(w, http.StatusBadRequest, "MISSING_FORMAT", "format field is required")
		return
	}

	quality, ok := formQuality(w, r, s.Cfg.Quality.Default)
	if !ok {
		return
	}

	out, ct, err := service.ConvertImage(file, format, quality, s.optimizerCfg())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(out)
}
