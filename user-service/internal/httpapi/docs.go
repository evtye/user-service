package httpapi

import (
	"bytes"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"training/user-service/api"
)

func registerDocs(r chi.Router) {
	r.Get("/swagger", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/swagger/", http.StatusMovedPermanently)
	})
	r.Get("/swagger/", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, req, "swagger.html", time.Time{}, bytes.NewReader(api.SwaggerHTML))
	})
	r.Get("/openapi.yaml", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		http.ServeContent(w, req, "openapi.yaml", time.Time{}, bytes.NewReader(api.OpenAPI))
	})
	dist := os.DirFS("/usr/share/swagger-ui")
	for _, name := range []string{"swagger-ui.css", "swagger-ui-bundle.js"} {
		r.Get("/swagger/"+name, func(w http.ResponseWriter, req *http.Request) {
			http.ServeFileFS(w, req, dist, name)
		})
	}
}
