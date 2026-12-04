package docker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeDaemon imite les routes utilisées de Docker Engine, sans Docker installé.
func fakeDaemon(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /containers/create", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") == "" {
			http.Error(w, "nom manquant", http.StatusBadRequest)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["HostConfig"]; !ok {
			http.Error(w, "HostConfig (publication du port) absent", http.StatusBadRequest)
			return
		}
		if body["Image"] == "inconnue" {
			http.Error(w, `{"message":"No such image"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"Id":"abc123","Warnings":[]}`))
	})
	mux.HandleFunc("POST /containers/abc123/start", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /containers/abc123/stop", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotModified) // déjà arrêté
	})
	mux.HandleFunc("POST /containers/ghost/start", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("DELETE /containers/abc123", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("force") != "true" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return httptest.NewServer(mux)
}

func TestCreateContainer(t *testing.T) {
	srv := fakeDaemon(t)
	defer srv.Close()
	c := New(srv.URL)

	id, err := c.CreateContainer(context.Background(), "web", "nginx", 8080)
	if err != nil || id != "abc123" {
		t.Fatalf("CreateContainer : id=%q err=%v", id, err)
	}
	if _, err := c.CreateContainer(context.Background(), "web", "inconnue", 80); err == nil {
		t.Fatal("image inconnue : une erreur était attendue")
	}
}

func TestStartStopRemove(t *testing.T) {
	srv := fakeDaemon(t)
	defer srv.Close()
	c := New(srv.URL)
	ctx := context.Background()

	if err := c.Start(ctx, "abc123"); err != nil {
		t.Fatalf("Start : %v", err)
	}
	if err := c.Stop(ctx, "abc123"); !errors.Is(err, ErrState) {
		t.Fatalf("Stop sur conteneur arrêté : attendu ErrState, obtenu %v", err)
	}
	if err := c.Start(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Start inconnu : attendu ErrNotFound, obtenu %v", err)
	}
	if err := c.Remove(ctx, "abc123"); err != nil {
		t.Fatalf("Remove : %v", err)
	}
	if err := c.Remove(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Remove inconnu : %v", err)
	}
}
