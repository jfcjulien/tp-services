// Package store persiste les services dans SQLite via database/sql.
// Toutes les requêtes utilisent des paramètres ? : aucune donnée n'est concaténée dans le SQL.
package store

import (
	"database/sql"
	"errors"
	"strings"

	"tp-services/internal/models"

	_ "modernc.org/sqlite" // driver pur Go : s'enregistre auprès de database/sql (CGO inutile)
)

var (
	// ErrNotFound : aucun service ne correspond à l'identifiant (404).
	ErrNotFound = errors.New("service introuvable")
	// ErrConflict : le nom est déjà pris (409).
	ErrConflict = errors.New("un service porte déjà ce nom")
)

// Store encapsule la connexion à la base.
type Store struct {
	db *sql.DB
}

// Open ouvre (ou crée) la base et la table services.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite gère mal les écritures concurrentes : une seule connexion ouverte.
	db.SetMaxOpenConns(1)

	const schema = `CREATE TABLE IF NOT EXISTS services (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		name         TEXT    NOT NULL UNIQUE,
		image        TEXT    NOT NULL,
		port         INTEGER NOT NULL,
		status       TEXT    NOT NULL,
		container_id TEXT    NOT NULL DEFAULT ''
	)`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close libère la connexion.
func (s *Store) Close() error {
	return s.db.Close()
}

// List renvoie tous les services (un tableau vide plutôt que null).
func (s *Store) List() ([]models.Service, error) {
	rows, err := s.db.Query(`SELECT id, name, image, port, status, container_id FROM services ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Service{}
	for rows.Next() {
		var sv models.Service
		if err := rows.Scan(&sv.ID, &sv.Name, &sv.Image, &sv.Port, &sv.Status, &sv.ContainerID); err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

// Get renvoie un service par son identifiant.
func (s *Store) Get(id int64) (models.Service, error) {
	var sv models.Service
	err := s.db.QueryRow(
		`SELECT id, name, image, port, status, container_id FROM services WHERE id = ?`, id,
	).Scan(&sv.ID, &sv.Name, &sv.Image, &sv.Port, &sv.Status, &sv.ContainerID)
	if errors.Is(err, sql.ErrNoRows) {
		return sv, ErrNotFound
	}
	return sv, err
}

// Create insère un service à l'état « created ». Le conteneur doit déjà exister côté Docker.
func (s *Store) Create(in models.ServiceInput, containerID string) (models.Service, error) {
	res, err := s.db.Exec(
		`INSERT INTO services (name, image, port, status, container_id) VALUES (?, ?, ?, ?, ?)`,
		in.Name, in.Image, in.Port, models.StatusCreated, containerID,
	)
	if err != nil {
		return models.Service{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Service{}, err
	}
	return s.Get(id)
}

// Update modifie le nom, l'image et le port. L'état et le conteneur ne changent pas.
func (s *Store) Update(id int64, in models.ServiceInput) (models.Service, error) {
	res, err := s.db.Exec(
		`UPDATE services SET name = ?, image = ?, port = ? WHERE id = ?`,
		in.Name, in.Image, in.Port, id,
	)
	if err != nil {
		return models.Service{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Service{}, ErrNotFound
	}
	return s.Get(id)
}

// SetState enregistre le nouvel état d'un service.
func (s *Store) SetState(id int64, status string) error {
	res, err := s.db.Exec(`UPDATE services SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete supprime un service.
func (s *Store) Delete(id int64) error {
	res, err := s.db.Exec(`DELETE FROM services WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// mapErr traduit la violation d'unicité SQLite en erreur métier.
func mapErr(err error) error {
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrConflict
	}
	return err
}
