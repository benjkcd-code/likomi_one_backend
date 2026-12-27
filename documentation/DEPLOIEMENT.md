# Déploiement et développement local

Prérequis de développement : Go 1.27, Docker avec Compose, PostgreSQL (fourni par Compose), Goose et sqlc.

## Avec Docker Compose

Depuis `likomi-one-backend` :

```powershell
docker compose -f deploiement/docker-compose.yml up --build
```

L'API est derrière Caddy sur le port `8080`. Vérifier `http://localhost:8080/api/v1/health/live` et `/api/v1/health/ready`. PostgreSQL utilise un volume Compose persistant. L'API et le worker sont ordonnés après le démarrage du conteneur PostgreSQL, mais n'attendent pas qu'il soit healthy; l'API peut démarrer et `/ready` reste à `503` tant que la base n'est pas joignable. Les identifiants Compose fournis sont uniquement locaux; ne pas les réutiliser en production. Le worker démarre puis attend son arrêt, car aucun consommateur de tâches métier n'est encore enregistré.

## Sans Docker

Copier `.env.example` vers `.env`, lancer PostgreSQL localement, puis exécuter `go run ./cmd/api` ou `go run ./cmd/worker`. Les deux commandes chargent `.env` du répertoire courant au démarrage (`-env-file .env` par défaut, `-env-file ""` pour l'ignorer sans supprimer le fichier). Une variable déjà définie dans le shell reste prioritaire.

## Render

Le paquet exécutable de l'API est `./cmd/api` (il n'y a pas de programme Go à la racine). Pour un service Web Render configuré dans le tableau de bord, utiliser :

- **Build Command** : `go build -tags netgo -ldflags '-s -w' -o app ./cmd/api`
- **Start Command** : `./app`
- **Health Check Path** : `/api/v1/health/live`

Le fichier `render.yaml` contient ces paramètres pour les déploiements Blueprint. L'API utilise `PORT` fourni par Render sauf si `HTTP_PORT` est explicitement défini. Ajouter `DATABASE_URL` dans les variables d'environnement Render; les autres intégrations (Supabase Storage, SMS, OCR) sont facultatives.

## Supabase PostgreSQL

Le backend Go se connecte directement à PostgreSQL avec `pgxpool`; il n'a pas besoin du SDK Supabase, d'une clé `anon` ni de la clé `service_role` **pour la base de données**. Le secret de base de données reste uniquement côté backend et ne doit jamais être ajouté à Flutter, au dépôt ou aux journaux. La clé `service_role` n'est utilisée que par l'adaptateur de stockage des fichiers du sac (section suivante).

1. Dans le tableau de bord Supabase, ouvrez **Connect** et copiez la chaîne PostgreSQL du projet.
2. Pour l'API/worker Go persistants, choisissez **Direct connection** si l'environnement d'exécution prend en charge IPv6. Sur un réseau IPv4 uniquement, choisissez **Session pooler** et utilisez exactement l'hôte et le nom d'utilisateur fournis par Supabase.
3. Copiez `.env.supabase.example` vers `.env`, remplacez l'URL modèle par la chaîne du tableau de bord et imposez `sslmode=require`. Encodez en URL les caractères réservés du mot de passe.
4. Réglez `DB_MAX_CONNECTIONS` selon les limites du projet : ce maximum s'applique séparément au pool API et au pool worker. Leur somme doit laisser de la capacité aux migrations, à l'administration et aux autres clients.

Le pooler **Transaction** (port `6543`) n'est pas le choix adapté à la configuration actuelle : pgx utilise par défaut un mode de statements préparés qui n'est pas compatible avec le pooler transactionnel partagé. Ne passez à ce mode qu'après avoir configuré et testé explicitement un `default_query_exec_mode` compatible et les limites de session associées.

Depuis PowerShell, après avoir rempli le fichier `.env`, lancer simplement le processus Go : `.env` est chargé au démarrage et une variable déjà présente dans le shell reste prioritaire. Pour ignorer le fichier, utiliser `-env-file ""`.

```powershell
go run ./cmd/api
```

L'API et le worker chargent `.env` du répertoire courant au démarrage, sans écraser les variables déjà présentes dans l'environnement. Pour Docker Compose avec Supabase, utiliser le fichier distinct qui ne démarre pas le conteneur PostgreSQL local :

```powershell
docker compose --env-file .env -f deploiement/docker-compose.supabase.yml up --build
```

Cette configuration exige `DATABASE_URL` et échoue au démarrage Compose si elle manque. La configuration locale habituelle `deploiement/docker-compose.yml` conserve son PostgreSQL local et n'est pas remplacée.

Pour héberger le frontend sur une origine distincte en production, définir aussi `APP_ENV=production` et `CORS_ALLOWED_ORIGINS=https://<origine-frontend>` dans le fichier `.env`. En développement, Flutter Web sur `localhost` est autorisé automatiquement.

Pour appliquer les migrations, vérifiez une dernière fois que `DATABASE_URL` désigne le projet Supabase attendu, puis lancez `make migrate-up` ou la commande Goose documentée dans `BASE_DE_DONNEES.md`. Cette opération modifie le schéma distant; elle n'est pas lancée par cette préparation. Vérifiez le projet et l'environnement avant de l'exécuter, et ne fournissez pas une URL de production non approuvée.

## Supabase Storage (fichiers du sac)

Les fichiers envoyés depuis « Mon sac » vont dans un bucket **privé** `sac`. Aucune URL publique n'est créée : le client demande un lien signé au backend.

1. Dans **Project Settings > API**, relever l'URL du projet et la clé `service_role` (ou une nouvelle clé secrète `sb_secret_...`).
2. Dans `likomi-one-backend/.env`, renseigner :

```text
SUPABASE_URL=https://<project-ref>.supabase.co
SUPABASE_SERVICE_ROLE_KEY=<clé service_role>
SUPABASE_STORAGE_BUCKET=sac
SUPABASE_CLASS_FILES_BUCKET=emplois_du_temps
SUPABASE_SIGNED_URL_TTL=1h
SUPABASE_MAX_UPLOAD_BYTES=20971520
```

3. Créer le bucket (idempotent) :

```powershell
go run ./cmd/storage-bucket
go run ./cmd/storage-bucket -bucket emplois_du_temps
```

La première commande prépare `sac` pour les documents ordinaires du Sac; la seconde prépare `emplois_du_temps` pour les fichiers ajoutés à la création d'une classe. Les deux buckets restent privés, sans restriction de type MIME, avec une limite de taille de 20 Mo par défaut. La commande lit d'abord les variables d'environnement, puis les valeurs absentes dans `.env` (option `-env-file`, `.env` par défaut), et accepte aussi `-url`, `-key`, `-bucket` et `-max-upload`. Sans clé de stockage, l'API démarre quand même : les notes texte et les playlists fonctionnent, l'envoi de fichiers répond `503 storage_unavailable`.

Cette lecture de `.env` est réservée aux outils d'administration : l'API et le worker continuent de lire uniquement les variables de l'environnement du processus.

4. Appliquer les migrations (`make migrate-up`) pour ajouter la colonne qui mémorise le bucket de chaque fichier, puis redémarrer l'API. La configuration `SUPABASE_*` est lue au démarrage uniquement. Vérifier les journaux pour les deux lignes de configuration des buckets.

Ne jamais mettre `SUPABASE_SERVICE_ROLE_KEY` dans l'application Flutter ni dans un fichier versionné : elle contourne toutes les règles d'accès du bucket.

## Outils SQL

Installer les versions épinglées dans `README.md`, puis lancer `make migrate-up` contre une base locale ou de test explicitement isolée et `make sqlc` après ajout de requêtes. Le dossier contient les sept migrations métier `001` à `007`, la migration technique conservée `00009`, puis les migrations `00010` à `00014` (gender, codes, redemptions, cours, sac). Ne pas exécuter ces commandes avec une URL de production non prévue pour une opération de migration.

## Production

Configurer TLS sur un reverse proxy Caddy, les certificats, les secrets, les limites de ressources et le collecteur OpenTelemetry. Mettre en place sauvegardes et restauration PostgreSQL, supervision, alertes et politique de rotation. Le Compose fourni sert au développement et ne constitue pas un déploiement de production.
