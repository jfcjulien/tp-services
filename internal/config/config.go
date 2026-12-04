// Package config lit la configuration de l'application depuis les variables d'environnement.
// Aucun secret n'est écrit dans le code : la clé d'API vient de l'environnement (cours 04).
package config

import (
	"errors"
	"os"
)

// Config regroupe les paramètres de démarrage.
type Config struct {
	Port       string // port d'écoute HTTP
	APIKey     string // clé attendue dans l'en-tête X-API-Key (obligatoire)
	DBPath     string // fichier SQLite
	DockerHost string // ex. unix:///var/run/docker.sock ou http://127.0.0.1:2375
	CORSOrigin string // seule origine autorisée à appeler l'API depuis un navigateur
}

// Load lit l'environnement et refuse de démarrer si la clé d'API est absente.
func Load() (Config, error) {
	cfg := Config{
		Port:       getenv("PORT", "8080"),
		APIKey:     os.Getenv("API_KEY"),
		DBPath:     getenv("DB_PATH", "services.db"),
		DockerHost: getenv("DOCKER_HOST", "unix:///var/run/docker.sock"),
		CORSOrigin: getenv("CORS_ORIGIN", "http://localhost:3000"),
	}
	if cfg.APIKey == "" {
		return cfg, errors.New("la variable d'environnement API_KEY est obligatoire")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
