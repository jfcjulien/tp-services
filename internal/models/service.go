// Package models décrit les données échangées et persistées par l'API.
package models

import (
	"errors"
	"regexp"
)

// États possibles d'un service.
const (
	StatusCreated = "created"
	StatusRunning = "running"
	StatusStopped = "stopped"
)

// Service est la ressource exposée par l'API : un conteneur Docker géré.
type Service struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Image       string `json:"image"`
	Port        int    `json:"port"`
	Status      string `json:"status"`
	ContainerID string `json:"container_id,omitempty"`
}

// ServiceInput est le corps attendu en création (POST) et en modification (PUT).
type ServiceInput struct {
	Name  string `json:"name"`
	Image string `json:"image"`
	Port  int    `json:"port"`
}

// nameRe reprend les règles de nommage des conteneurs Docker.
var nameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

// Validate vérifie les champs avant tout traitement. Une erreur donne un 400.
func (in ServiceInput) Validate() error {
	if !nameRe.MatchString(in.Name) {
		return errors.New("name : 1 à 63 caractères alphanumériques, tiret ou underscore")
	}
	if in.Image == "" || len(in.Image) > 255 {
		return errors.New("image : requise, 255 caractères maximum")
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("port : entre 1 et 65535")
	}
	return nil
}
