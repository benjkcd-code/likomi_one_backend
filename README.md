# Likomi One Backend

Backend Go de l'application Flutter Likomi One, organisé en monolithe modulaire avec deux processus (`api` et `worker`). L'API comprend notamment les parcours identité/session et les modules métier déjà implémentés ; l'OTP téléphone et son transport eSMS sont décrits dans [la documentation eSMS Africa](documentation/ESMS_AFRICA.md).

## Versions et outils

- Go 1.27.4
- Chi v5.5.0
- pgx/v5 v5.13.0 et `pgxpool`
- OpenTelemetry HTTP v0.72.0
- PostgreSQL 16 dans le Compose de développement
- Goose v3.30.0 pour les migrations
- sqlc v1.31.1 pour les accès SQL typés
- Docker Compose et k6 pour les vérifications de charge

Les versions d'outils sont épinglées dans les commandes ci-dessous; les versions patch et images devront être réévaluées avant une mise en production.

## Démarrage

Avec Docker Desktop :

```powershell
docker compose -f deploiement/docker-compose.yml up --build
```

Ou avec Go et PostgreSQL installés localement :

```powershell
Copy-Item .env.example .env
go mod tidy
go run ./cmd/api
```

L'API charge `.env` du répertoire courant au démarrage, sans écraser une variable déjà définie dans le shell. L'API expose `GET /api/v1/health/live` et `GET /api/v1/health/ready`. Le worker démarre et s'arrête proprement mais n'a pas encore de gestionnaire métier.

## Commandes de qualité

```powershell
gofmt -w (Get-ChildItem cmd,internal,tests -Recurse -Filter *.go | ForEach-Object FullName)
go test ./...
go vet ./...
go build ./...
```

Installer les outils SQL :

```powershell
go install github.com/pressly/goose/v3/cmd/goose@v3.30.0
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
```

Puis `make migrate-up` et `make sqlc` après configuration de `DATABASE_URL`. Le schéma initial est découpé en sept migrations Goose (`001_foundation_users.sql` à `007_personal_tools.sql`); les évolutions ultérieures sont ajoutées comme migrations versionnées dans `bd/migrations/`. La migration `00034_parental_consent_qr.sql` met en place les références QR et l'historique des décisions parentales. `bd/database/schema.sql` sert de schéma sqlc et doit rester cohérent avec les migrations applicables.

Pour une base distante Supabase, suivre `documentation/DEPLOIEMENT.md` et partir de `.env.supabase.example`. Utiliser `deploiement/docker-compose.supabase.yml` pour lancer l'API/worker sans le PostgreSQL local, avec connexion directe (IPv6) ou session pooler (IPv4); ne jamais exposer l'URL PostgreSQL dans Flutter. Aucune migration distante n'est exécutée automatiquement.

## Architecture et documentation

Lire `documentation/ARCHITECTURE.md` pour les frontières et règles d'import, `MODULES.md` pour les responsabilités métier, `DEVELOPPEMENT.md` pour ajouter un module et exécuter les tests, `WORKER.md` pour le processus de tâches, puis `BASE_DE_DONNEES.md`, `API.md`, `MISTRAL_OCR.md`, `ESMS_AFRICA.md`, `SECURITE.md` et `DEPLOIEMENT.md`.
