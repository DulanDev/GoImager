package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"
)

func (s *Server) OpenAPI(w http.ResponseWriter, r *http.Request) {
	if len(s.OpenAPIYAML) == 0 {
		http.NotFound(w, r)
		return
	}
	wantJSON := strings.HasSuffix(r.URL.Path, ".json") ||
		strings.Contains(r.Header.Get("Accept"), "application/json")
	if !wantJSON {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(s.OpenAPIYAML)
		return
	}
	var doc interface{}
	if err := yaml.Unmarshal(s.OpenAPIYAML, &doc); err != nil {
		http.Error(w, "openapi: yaml parse: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (s *Server) SwaggerUI() http.Handler {
	if s.UIFS == nil {
		return http.NotFoundHandler()
	}
	return http.StripPrefix("/docs", http.FileServer(http.FS(s.UIFS)))
}
