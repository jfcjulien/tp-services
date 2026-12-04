package middleware

import (
	"log/slog"
	"net/http"
)

// Recovery intercepte les panic : le serveur reste debout et répond 500 (équivalent de gin.Recovery).
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic récupéré", "erreur", rec, "path", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"message":"erreur interne"}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
