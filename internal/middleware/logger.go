package middleware

import (
	"log/slog"
	"net"
	"net/http"
	"time"
)

// statusRecorder mémorise le code de retour que le contrôleur a écrit.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Logger écrit une ligne structurée par requête : méthode, chemin, code, durée, IP.
// Les niveaux suivent le code : Info (2xx/3xx), Warn (4xx), Error (5xx).
// Les en-têtes ne sont jamais journalisés : la clé d'API ne fuit pas dans les logs.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}
		slog.Log(r.Context(), level, "requête",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duree", time.Since(start).String(),
			"ip", clientIP(r),
		)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
