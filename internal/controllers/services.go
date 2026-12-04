// Package controllers traite les requêtes HTTP : lit l'entrée, appelle le store et Docker,
// puis écrit la réponse. La logique de routage est dans routes, la persistance dans store.
package controllers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"tp-services/internal/docker"
	"tp-services/internal/models"
	"tp-services/internal/store"
)

// dockerTimeout borne chaque appel au démon Docker. Il doit dépasser le délai de grâce
// de « docker stop » (10 s par défaut), sinon l'API répond 502 alors que le conteneur s'arrête.
const dockerTimeout = 30 * time.Second

// Services regroupe les contrôleurs de la ressource « services ».
type Services struct {
	Store  *store.Store
	Docker *docker.Client
}

// List : GET /services
func (h *Services) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.Store.List()
	if err != nil {
		internalError(w, "liste des services", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// Get : GET /services/{id}
func (h *Services) Get(w http.ResponseWriter, r *http.Request) {
	sv, ok := h.load(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, sv)
}

// Create : POST /services. Crée le conteneur côté Docker (sans le démarrer), puis enregistre le service.
func (h *Services) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dockerTimeout)
	defer cancel()

	containerID, err := h.Docker.CreateContainer(ctx, in.Name, in.Image, in.Port)
	if err != nil {
		slog.Warn("création du conteneur refusée", "erreur", err)
		writeError(w, http.StatusBadGateway, "Docker a refusé la création du conteneur")
		return
	}
	sv, err := h.Store.Create(in, containerID)
	if err != nil {
		// Évite un conteneur orphelin si l'enregistrement échoue (ex. nom déjà pris).
		if rbErr := h.Docker.Remove(ctx, containerID); rbErr != nil {
			slog.Error("conteneur orphelin à supprimer à la main", "container_id", containerID, "erreur", rbErr)
		}
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, store.ErrConflict.Error())
			return
		}
		internalError(w, "enregistrement du service", err)
		return
	}
	w.Header().Set("Location", "/services/"+strconv.FormatInt(sv.ID, 10))
	writeJSON(w, http.StatusCreated, sv)
}

// Update : PUT /services/{id}. Met à jour l'enregistrement uniquement (le conteneur n'est pas recréé).
func (h *Services) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	sv, err := h.Store.Update(id, in)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, store.ErrConflict.Error())
		return
	}
	if err != nil {
		internalError(w, "mise à jour du service", err)
		return
	}
	writeJSON(w, http.StatusOK, sv)
}

// Delete : DELETE /services/{id}. Supprime le conteneur puis l'enregistrement.
func (h *Services) Delete(w http.ResponseWriter, r *http.Request) {
	sv, ok := h.load(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dockerTimeout)
	defer cancel()

	if sv.ContainerID != "" {
		// Un conteneur déjà absent côté Docker ne doit pas bloquer la suppression.
		if err := h.Docker.Remove(ctx, sv.ContainerID); err != nil && !errors.Is(err, docker.ErrNotFound) {
			slog.Warn("suppression du conteneur échouée", "erreur", err)
			writeError(w, http.StatusBadGateway, "Docker a refusé la suppression du conteneur")
			return
		}
	}
	if err := h.Store.Delete(sv.ID); err != nil {
		internalError(w, "suppression du service", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Start : POST /services/{id}/start
func (h *Services) Start(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, models.StatusRunning)
}

// Stop : POST /services/{id}/stop
func (h *Services) Stop(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, models.StatusStopped)
}

// transition démarre ou arrête le conteneur, puis met à jour l'état enregistré.
func (h *Services) transition(w http.ResponseWriter, r *http.Request, target string) {
	sv, ok := h.load(w, r)
	if !ok {
		return
	}
	if sv.Status == target {
		writeError(w, http.StatusConflict, "le service est déjà dans cet état")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dockerTimeout)
	defer cancel()

	var err error
	if target == models.StatusRunning {
		err = h.Docker.Start(ctx, sv.ContainerID)
	} else {
		err = h.Docker.Stop(ctx, sv.ContainerID)
	}
	switch {
	case errors.Is(err, docker.ErrState):
		// Docker dit déjà que le conteneur est dans l'état demandé : on aligne l'enregistrement.
		// L'appel ne se répète donc pas à la prochaine demande.
	case errors.Is(err, docker.ErrNotFound):
		writeError(w, http.StatusNotFound, "le conteneur n'existe plus côté Docker")
		return
	case err != nil:
		slog.Warn("commande Docker échouée", "erreur", err)
		writeError(w, http.StatusBadGateway, "Docker n'a pas pu exécuter la commande")
		return
	}
	if err := h.Store.SetState(sv.ID, target); err != nil {
		internalError(w, "mise à jour de l'état", err)
		return
	}
	sv.Status = target
	writeJSON(w, http.StatusOK, sv)
}

// load lit l'identifiant de l'URL puis le service correspondant (400 ou 404 sinon).
func (h *Services) load(w http.ResponseWriter, r *http.Request) (models.Service, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return models.Service{}, false
	}
	sv, err := h.Store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return sv, false
	}
	if err != nil {
		internalError(w, "lecture du service", err)
		return sv, false
	}
	return sv, true
}
