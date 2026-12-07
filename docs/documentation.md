# Documentation du TP — API REST de gestion de services Docker

## 1. Objet

L'API gère des **services**, c'est-à-dire des conteneurs Docker décrits par un nom, une image et un port. Elle enregistre chaque service dans une base SQLite et pilote réellement le démon Docker : création, démarrage, arrêt et suppression du conteneur correspondant. Le service externe est donc Docker Engine, manipulé via son API HTTP.

## 2. Architecture et séparation des fichiers

Le code suit le découpage vu en cours (03 et 04) : le routage décide *quelle* route répond, le contrôleur décide *quoi* répondre, le modèle décrit les données, et la couche de persistance ou de service externe agit sur le monde réel.

| Dossier | Rôle | Cours associé |
|---|---|---|
| `cmd/api` | Démarrage, lecture de la configuration, arrêt propre | 01, 03 |
| `internal/routes` | Déclaration des routes et chaîne de middlewares | 03 (routage), 04 (groupes) |
| `internal/controllers` | Lecture de l'entrée, appel des couches, réponse JSON | 03 (writeJSON) |
| `internal/models` | Structures `Service` et `ServiceInput`, règles de validation | 03 (models.go) |
| `internal/store` | Persistance SQLite, requêtes paramétrées (« rw » de la base) | 03 (SQLite) |
| `internal/docker` | Client du service externe (lecture et écriture de conteneurs) | 01 (dépendances) |
| `internal/middleware` | Intercepteurs : recovery, logs, temps de réponse, CORS, clé d'API | 04 |

Le flux d'une requête est le suivant : `Recovery → Logger → ResponseTime → CORS → routeur → APIKey (routes protégées) → contrôleur → store et/ou Docker → réponse`.

## 3. Choix techniques et justifications

**net/http plutôt que Gin.** Le routeur de Go 1.22 gère les méthodes et les paramètres (`GET /services/{id}`), et les codes 404 et 405 sont automatiques. Le projet n'a ainsi qu'une seule dépendance tierce. Les middlewares sont écrits à la main, ce qui permet d'expliquer le mécanisme (cours 04). Gin reste une alternative possible.

**SQLite via modernc.org/sqlite.** Le driver est écrit en Go pur, donc sans compilateur C. La connexion est limitée à une seule ouverture pour éviter les erreurs « database is locked ». Toutes les requêtes sont paramétrées avec `?`, ce qui empêche l'injection SQL.

**Docker comme service externe.** Le sujet cite Docker explicitement, et le cours étudie les conteneurs (exercice du Dockerfile). Le client parle à l'API HTTP du démon, sans jamais lancer de commande shell : aucune chaîne utilisateur n'atteint un interpréteur.

**Création en deux temps.** `POST /services` crée le conteneur côté Docker (sans le démarrer), puis enregistre le service. Si l'enregistrement échoue, par exemple nom déjà pris en base, le conteneur est supprimé pour éviter un orphelin. Si cette suppression échoue elle-même, l'erreur est journalisée avec l'identifiant du conteneur : il faut alors le supprimer à la main.

**Port publié.** Le port du service est publié sur le même port de l'hôte (`HostConfig.PortBindings`), sinon le service ne serait pas joignable depuis l'extérieur.

## 4. Routes et codes de retour

| Méthode | Route | Rôle | Codes |
|---|---|---|---|
| GET | `/health` | État de l'API (public) | 200 |
| GET | `/services` | Liste des services | 200 |
| POST | `/services` | Création (conteneur + enregistrement) | 201, 400, 409, 502 |
| GET | `/services/{id}` | Détail d'un service | 200, 400, 404 |
| PUT | `/services/{id}` | Modification du nom, de l'image ou du port | 200, 400, 404, 409 |
| DELETE | `/services/{id}` | Suppression du conteneur puis de l'enregistrement | 204, 400, 404, 502 |
| POST | `/services/{id}/start` | Démarrage du conteneur | 200, 400, 404, 409, 502 |
| POST | `/services/{id}/stop` | Arrêt du conteneur | 200, 400, 404, 409, 502 |

Les codes suivent la sémantique HTTP :

- **201** à la création, avec l'en-tête `Location` pointant vers la ressource.
- **204** sans contenu après suppression.
- **400** pour une entrée mal formée : identifiant non numérique, JSON invalide, champ inconnu, données en trop, valeur hors règle.
- **401** quand la clé `X-API-Key` est absente ou fausse (les routes protégées uniquement).
- **404** pour une ressource absente.
- **405** pour une méthode non prévue sur une route existante (routeur natif de Go).
- **409** pour un conflit de la base : nom déjà pris, ou service déjà dans l'état demandé (par exemple démarrer un service déjà démarré).
- **500** pour une erreur interne (base inaccessible, panic) : le détail n'est pas renvoyé au client, il est journalisé.
- **502** quand le démon Docker refuse l'opération. C'est le cas, par exemple, d'un nom de conteneur déjà pris côté Docker ou d'une image absente de la machine.

Les erreurs de l'API ont la forme `{"message": "..."}`. Les 404 et 405 produits par le routeur natif de Go sont en texte brut.

## 5. Sécurité

- **Secrets hors du code.** La clé `API_KEY` vient de l'environnement. Le serveur refuse de démarrer si elle est absente (cours 04).
- **Authentification par clé.** Les routes sensibles exigent l'en-tête `X-API-Key`. La comparaison est faite à temps constant (`crypto/subtle`). Une clé absente ou fausse donne 401.
- **Logs sans secret.** Le logger écrit la méthode, le chemin, le code, la durée et l'IP, jamais les en-têtes.
- **Entrées validées.** Le nom suit les règles de Docker, le port est borné, le JSON est limité à 1 Mo et refuse les champs inconnus.
- **CORS restreint.** Une seule origine est autorisée (`CORS_ORIGIN`). CORS protège le navigateur de l'utilisateur, pas l'API : la clé reste donc obligatoire.
- **Recovery.** Un panic donne une réponse 500 au lieu de faire tomber le serveur.
- **Limite connue.** Le socket Docker équivaut à des droits root. L'utilisateur du service doit appartenir au groupe `docker` et l'accès doit rester restreint à cette machine.
- **Limite connue.** L'API parle en HTTP clair : la clé `X-API-Key` circule sans chiffrement. En production, il faudrait placer l'API derrière un reverse proxy en HTTPS.

## 6. Critère initiative (6 points)

Les ajouts retenus viennent tous du cours : authentification par clé en middleware de groupe (cours 04), CORS avec preflight 204 et `Vary: Origin`, logs structurés par niveau selon le code (`log/slog`), en-tête `X-Response-Time` posé au bon moment (piège du cours), récupération des panic, validation stricte. Le temps de réponse est posé juste avant l'envoi du statut : une fois `WriteHeader` appelé, les en-têtes ne peuvent plus être modifiés.

## 7. Tests

Les tests s'exécutent sans Docker installé :

- `internal/store` : CRUD complet sur une base SQLite temporaire, doublon de nom, identifiants inconnus.
- `internal/docker` : création, démarrage, arrêt (304 traduit en erreur d'état), suppression, contre un faux serveur HTTP.
- `internal/routes` : parcours complet de bout en bout (vrai store, faux démon), clé absente ou fausse, validation, doublon, 405 et 404, préflight CORS, en-tête `X-Response-Time`.

Commande : `go test ./...`. Résultat au moment de la rédaction : tous les paquets passent.

Vérification manuelle du binaire : le serveur démarre, `/health` renvoie 200, une requête sans clé renvoie 401, une liste avec clé renvoie 200, une création sans Docker renvoie 502 et le préflight CORS renvoie 204. La clé n'apparaît dans aucun log.

## 8. Déploiement (exécuté sur une VM VirtualBox locale)

Environnement réel : VM VirtualBox `tp-debian` (Debian 13.8, 2 Go de RAM, 2 processeurs), réseau NAT avec redirections (SSH hôte 2222 vers VM 22, API hôte 8090 vers VM 8080). Le port 8080 de l'hôte est déjà pris par un Apache local, d'où le choix de 8090.

Résultats vérifiés depuis l'hôte : `/health` 200, sans clé 401, liste avec clé 200, création 201, démarrage et arrêt 200 (environ 0,6 s), suppression 204, préflight CORS 204, clé fausse 401. La clé n'apparaît dans aucun journal. Le service `tp-services` est activé au démarrage.

Procédure suivie :

1. Compiler pour Linux : `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o tp-api ./cmd/api`.
2. Installer Docker sur la VM Debian (`apt install docker.io`) et créer l'utilisateur `tpservices` dans le groupe `docker`.
3. Copier le binaire dans `/opt/tp-services/tp-api`, puis `deploy/tp-services.service` dans `/etc/systemd/system/`.
4. Créer `/etc/tp-services/tp-services.env` (chmod 600) contenant `API_KEY=...`.
5. Activer : `systemctl daemon-reload && systemctl enable --now tp-services`.
6. Vérifier : `curl -i http://<ip>:8080/health`, puis une requête protégée avec la clé.

**Non vérifié** : cette procédure n'a pas été exécutée sur une VM Debian, car aucune VM n'était disponible à la rédaction.

## 9. Limites et améliorations possibles

- **PUT** : seul l'enregistrement est mis à jour. Le conteneur Docker, son nom, son image et son port ne sont pas recréés. Une modification d'image ou de port n'est donc pas répercutée côté Docker. Solution possible : supprimer puis recréer le conteneur dans le PUT.
- **Image** : l'image n'est pas tirée automatiquement. Il faut exécuter `docker pull <image>` sur la VM avant la création, sinon l'API répond 502. Solution possible : appeler l'API d'images de Docker avant la création.
- **Port** : le port de l'hôte est identique au port du service. Deux services ne peuvent donc pas utiliser le même port.
- **Données** : la base reste locale à la VM, sans sauvegarde automatique.
- **Tests** : pas de test avec le vrai démon Docker, car Docker n'est pas installé sur le poste. Le test de concurrence `go test -race` n'a pas pu être lancé (CGO absent sur le poste).

## 10. Utilisation de l'intelligence artificielle

Une IA générative a été utilisée pour réaliser ce TP : **Claude**, le modèle d'Anthropic, au travers de l'outil **Claude Code**.

Elle a servi à :

- écrire et structurer le code Go (routes, contrôleurs, middlewares, store, client Docker) ;
- écrire les tests unitaires et de bout en bout ;
- rédiger le README et cette documentation.

Les choix techniques ont été relus et compris avant d'être retenus. Les tests ont été exécutés et le déploiement a été réalisé sur la VM décrite au §8. L'auteur reste responsable du contenu rendu.
