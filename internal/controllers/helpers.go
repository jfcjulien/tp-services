package controllers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"tp-services/internal/models"
)

// maxBodyBytes limite la taille d'une requête (protection contre les corps énormes).
const maxBodyBytes = 1 << 20

// writeJSON envoie une réponse JSON avec son statut. L'ordre compte : l'en-tête
// Content-Type doit être posé avant WriteHeader (cours 03).
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// writeError envoie un message d'erreur JSON uniforme : {"message": "..."}.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"message": msg})
}

// internalError journalise la cause réelle et ne l'expose pas au client.
func internalError(w http.ResponseWriter, action string, err error) {
	slog.Error("erreur interne", "action", action, "erreur", err)
	writeError(w, http.StatusInternalServerError, "erreur interne")
}

// parseID convertit {id} en entier. Une valeur non numérique donne 400 (cours 03).
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "identifiant invalide")
		return 0, false
	}
	return id, true
}

// decodeInput lit le JSON du corps, refuse les champs inconnus et valide les valeurs.
func decodeInput(w http.ResponseWriter, r *http.Request) (models.ServiceInput, bool) {
	var in models.ServiceInput
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() {
		// dec.More() détecte des données en trop après le premier objet JSON.
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return in, false
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return in, false
	}
	return in, true
}

// Health : GET /health (route publique, sans clé d'API).
func Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
