# TP Services — API REST de gestion de conteneurs Docker

API REST écrite en Go (`net/http`, routeur Go 1.22+), persistance SQLite (`modernc.org/sqlite`, pur Go) et pilotage du démon Docker Engine (service externe) via son API HTTP.

## Structure

```
tp-services/
├── cmd/api/main.go            point d'entrée : config, base, Docker, serveur, arrêt propre
├── internal/config/           lecture des variables d'environnement (API_KEY obligatoire)
├── internal/routes/           déclaration des routes et empilement des middlewares
├── internal/controllers/      traitement des requêtes (services.go, helpers.go)
├── internal/models/           structures de données et validation
├── internal/store/            persistance SQLite (requêtes paramétrées)
├── internal/docker/           client du service externe (Docker Engine)
├── internal/middleware/       recovery, logger, responsetime, cors, auth
├── deploy/tp-services.service unité systemd
└── docs/                      documentation du rendu
```

## Lancer en local

```powershell
$env:API_KEY = "une-cle-secrete"
go run ./cmd/api
```

Variables : `API_KEY` (obligatoire), `PORT` (8080), `DB_PATH` (services.db), `DOCKER_HOST` (unix:///var/run/docker.sock), `CORS_ORIGIN` (http://localhost:3000).

## Tests

```powershell
go test ./...
```

Les tests n'exigent pas Docker : le client est testé contre un faux serveur HTTP, et les routes sont testées de bout en bout avec un vrai store SQLite temporaire.

## Routes

| Méthode | Route | Protection | Réponses |
|---|---|---|---|
| GET | /health | publique | 200 |
| GET | /services | X-API-Key | 200 |
| POST | /services | X-API-Key | 201, 400, 409, 502 |
| GET | /services/{id} | X-API-Key | 200, 400, 404 |
| PUT | /services/{id} | X-API-Key | 200, 400, 404, 409 |
| DELETE | /services/{id} | X-API-Key | 204, 400, 404, 502 |
| POST | /services/{id}/start | X-API-Key | 200, 400, 404, 409, 502 |
| POST | /services/{id}/stop | X-API-Key | 200, 400, 404, 409, 502 |

Les erreurs de l'API ont la forme `{"message": "..."}`. Une route inconnue donne 404 et une méthode non prévue donne 405 : ces deux réponses viennent du routeur natif de Go et sont en texte brut.

Prérequis sur la VM : l'image doit être présente localement (`docker pull <image>`), sinon la création répond 502. Voir `docs/documentation.md` §9 pour les limites connues.

## Utilisation de l'IA

Une IA générative (Claude, d'Anthropic, via l'outil Claude Code) a été utilisée pour réaliser ce TP : aide à l'écriture du code, des tests et de la documentation. Le détail figure dans `docs/documentation.md` §10.
