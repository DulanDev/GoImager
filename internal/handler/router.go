package handler

import (
	"net/http"

	"github.com/gorilla/mux"

	"github.com/DulanDev/GoImager/internal/config"
	"github.com/DulanDev/GoImager/internal/middleware"
)

func NewRouter(srv *Server, cfg config.Config) http.Handler {
	r := mux.NewRouter()

	rl := middleware.NewRateLimiter(cfg.RateLimit.RPS, cfg.RateLimit.RPM)

	r.Use(middleware.ProcessingTimeAdapter())
	r.Use(middleware.AuthAdapter(cfg.Auth.APIKey))
	r.Use(rl.Adapter())
	r.Use(middleware.RequestLogger(srv.Log))

	r.HandleFunc("/health", srv.Health).Methods("GET")
	r.HandleFunc("/info", srv.Info).Methods("POST")
	r.HandleFunc("/resize", srv.Resize).Methods("POST")
	r.HandleFunc("/convert", srv.Convert).Methods("POST")
	r.HandleFunc("/optimize", srv.Optimize).Methods("POST")
	r.HandleFunc("/thumbnail", srv.Thumbnail).Methods("POST")
	r.Handle("/process", middleware.VerifySign(cfg.Auth.SigningKeysList(), http.HandlerFunc(srv.Process))).Methods("GET")
	r.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("GoImager"))
	}).Methods("GET")
	r.HandleFunc("/openapi.yaml", srv.OpenAPI).Methods("GET")
	r.HandleFunc("/openapi.json", srv.OpenAPI).Methods("GET")
	r.PathPrefix("/docs").Handler(srv.SwaggerUI()).Methods("GET")

	return r
}
