package middleware

import (
	"crypto/subtle"
	"net/http"
)

// APIKey protège une route : la requête doit porter la clé dans l'en-tête X-API-Key.
// Clé absente ou fausse : 401 (on ne sait pas qui appelle, cours 04).
// La comparaison se fait à temps constant pour ne pas révéler la clé caractère par caractère.
func APIKey(expected string) Middleware {
	want := []byte(expected)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := []byte(r.Header.Get("X-API-Key"))
			if len(got) == 0 || subtle.ConstantTimeCompare(got, want) != 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"clé d'API absente ou invalide"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
