# Procédures de développement

## Prérequis

Go selon `go.mod`; PostgreSQL est nécessaire uniquement pour les parcours qui utilisent réellement la base. Docker Compose fournit l'environnement local. Goose et sqlc sont des outils CLI distincts du binaire de l'application.

## Vérifications

Depuis la racine `likomi-one-backend` :

```powershell
gofmt -w (Get-ChildItem cmd,internal,tests -Recurse -Filter *.go | ForEach-Object FullName)
go test ./...
go vet ./...
go build ./...
```

L'intégration PostgreSQL dans `tests/integration/` ignore le test si `DATABASE_URL` n'est pas définie. Pour valider une base, utiliser une base de test isolée, jamais une base de production.

## Interface d'administration (développement)

En `APP_ENV=development`, l'API monte `http://localhost:8080/admin`. Cette page génère les codes professeurs (inscription et reconnexion) et liste les professeurs existants, sans authentification. Elle ne doit pas être exposée hors développement : hors `development`, les routes `/admin` et `/api/v1/admin/*` ne sont pas enregistrées et les CLI `cmd/teacher-code` / `cmd/teacher-login-code` restent le seul moyen d'émettre un code.

## Ajouter un module ou faire évoluer un module existant

1. Décrire le besoin, le propriétaire métier et les dépendances avant d'écrire du code. Pour une décision structurante, ajouter un ADR dans `documentation/decisions/`.
2. Réutiliser un des 12 modules approuvés. Ne pas créer un module pour chaque table ou endpoint.
3. Écrire d'abord l'invariant et les types du domaine, sans importer Chi, pgx, sqlc ou un autre module privé.
4. Ajouter dans `application/` un cas d'utilisation et les ports minimaux nécessaires. Définir les interfaces côté consommateur.
5. Implémenter l'adaptateur dans `infrastructure/postgres/`, ajouter les requêtes annotées sqlc dans `bd/requetes/<module>/` et leurs tests.
6. Ajouter les handlers et routes dans `transport/http/`; garder les règles de métier hors des handlers.
7. Exposer uniquement la composition nécessaire via `module.go` et enregistrer le module dans le processus concerné.
8. Mettre à jour OpenAPI, documentation, tests domaine/application/HTTP, intégration et contrat selon le changement.
9. Exécuter les vérifications ci-dessus. Tester migrations et rollback uniquement sur une base de test jetable.

Ne pas ajouter de flux mot de passe ou de récupération de compte sans décision produit. Le login OTP téléphone existant doit réutiliser les ports, la persistance et les sessions du module identité.

## Placement des tests

- Domaine et application : fichiers `*_test.go` dans le package testé, avec ports simulés pour les cas d'utilisation.
- Adaptateurs PostgreSQL : tests d'intégration près de `infrastructure/postgres/` si leur cycle de vie est local au module; tests multi-modules dans `tests/integration/`.
- Handlers : tests HTTP `httptest` dans `transport/http/`.
- Contrat OpenAPI : `tests/contrats/`.
- Parcours end-to-end : `tests/e2e/` à créer uniquement lorsqu'un parcours complet existe.
- Charge : scénarios k6 dans `tests/charge/`, avec cible explicitement fournie via `BASE_URL`.

Un test d'intégration ne doit pas dépendre implicitement d'une base locale partagée ni modifier des données utilisateur.
