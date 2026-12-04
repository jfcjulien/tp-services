// Package routes déclare les routes de l'API et empile les middlewares.
package routes

import (
	"net/http"

	"tp-services/internal/config"
	"tp-services/internal/controllers"
	"tp-services/internal/middleware"
)

// New construit le handler complet. Ordre des middlewares (le premier reçoit la requête) :
// Recovery → Logger → ResponseTime → CORS → routeur → (APIKey sur les routes protégées) → contrôleur.
func New(cfg config.Config, h *controllers.Services) http.Handler {
	mux := http.NewServeMux()
	auth := middleware.APIKey(cfg.APIKey)

	// Route publique.
	mux.HandleFunc("GET /health", controllers.Health)

	// Routes protégées par X-API-Key.
	mux.Handle("GET /services", auth(http.HandlerFunc(h.List)))
	mux.Handle("POST /services", auth(http.HandlerFunc(h.Create)))
	mux.Handle("GET /services/{id}", auth(http.HandlerFunc(h.Get)))
	mux.Handle("PUT /services/{id}", auth(http.HandlerFunc(h.Update)))
	mux.Handle("DELETE /services/{id}", auth(http.HandlerFunc(h.Delete)))
	mux.Handle("POST /services/{id}/start", auth(http.HandlerFunc(h.Start)))
	mux.Handle("POST /services/{id}/stop", auth(http.HandlerFunc(h.Stop)))

	return middleware.Recovery(
		middleware.Logger(
			middleware.ResponseTime(
				middleware.CORS(cfg.CORSOrigin)(mux),
			),
		),
	)
}
