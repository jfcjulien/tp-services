package middleware

import "net/http"

// CORS autorise une seule origine (celle du front) à lire les réponses de l'API.
// Le navigateur fait d'abord une requête OPTIONS (preflight) : on y répond 204 sans
// appeler le contrôleur. CORS protège l'utilisateur dans son navigateur, pas l'API :
// la clé d'API reste donc obligatoire.
func CORS(origin string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Vary : le cache ne doit pas réutiliser une réponse faite pour une autre origine.
			w.Header().Add("Vary", "Origin")
			if r.Header.Get("Origin") == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
