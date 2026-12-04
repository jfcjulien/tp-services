package middleware

import (
	"net/http"
	"time"
)

// timedWriter pose l'en-tête X-Response-Time juste avant d'envoyer le statut.
// Piège du cours 04 : une fois WriteHeader appelé, les en-têtes sont figés, donc on ne peut
// pas les ajouter après c.Next(). On les pose donc au moment de l'écriture du statut.
type timedWriter struct {
	http.ResponseWriter
	start time.Time
	wrote bool
}

func (t *timedWriter) WriteHeader(code int) {
	if !t.wrote {
		t.Header().Set("X-Response-Time", time.Since(t.start).String())
		t.wrote = true
	}
	t.ResponseWriter.WriteHeader(code)
}

func (t *timedWriter) Write(b []byte) (int, error) {
	if !t.wrote {
		t.WriteHeader(http.StatusOK)
	}
	return t.ResponseWriter.Write(b)
}

// ResponseTime mesure la durée du traitement et l'expose dans X-Response-Time.
func ResponseTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&timedWriter{ResponseWriter: w, start: time.Now()}, r)
	})
}
