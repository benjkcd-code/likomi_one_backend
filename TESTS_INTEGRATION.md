# Tests d’intégration et validation de bout en bout

## Portée réelle

Le backend possède des routes de compte et de session ainsi qu'un parcours OTP téléphone. Les tests OTP applicatifs et HTTP utilisent des doubles et n'envoient aucun SMS réel. Le schéma ne contient aucun mot de passe ; aucun test de mot de passe n'est donc prévu.

La suite teste à la place les composants actuellement implémentés :

- migrations Goose réelles, appliquées dans un schéma temporaire PostgreSQL;
- repository identité généré par sqlc contre ce schéma;
- validation d’un secret de test dont seule l’empreinte SHA-256 est stockée;
- session active/inconnue, utilisateur supprimé, rôle et révocation propriétaire;
- middleware Bearer HTTP réel autour d’un handler de test, sans ajouter de route à l’API;
- génération et vérification OTP, expiration, empreinte HMAC, consommation unique et limites de tentatives avec dépôts/fournisseurs simulés;
- adaptation HTTP du fournisseur eSMS avec tests locaux de requête, erreurs fournisseur et timeout;
- test Sandbox eSMS facultatif, opt-in explicite et limité aux clés `esms_test_`;
- conservation de l’état de session et de révocation après fermeture et recréation de pools PostgreSQL.

Le handler HTTP de test dédié à l’authentification de session n’est pas un endpoint produit. Les routes de production incluent les chemins identité, OTP et santé déclarés dans `api/specification_openapi.yaml`.

## Prérequis PostgreSQL

- Une instance PostgreSQL accessible.
- Une base de test **créée au préalable** et nommée exactement `test` ou terminant par `_test`.
- Un compte PostgreSQL ayant les droits `CREATE` et `DROP` de schéma dans cette base.
- Le CLI Goose présent dans `PATH`.
- Go selon la version du module.

Le test exige `IDENTITE_TEST_DATABASE_URL`; il n’utilise jamais `DATABASE_URL`. Définir cette variable localement vers la base dédiée (ne pas mettre de secret dans un commit ou un rapport) :

```powershell
$env:IDENTITE_TEST_DATABASE_URL = "postgres://<user>:<password>@127.0.0.1:5432/likomi_one_test?sslmode=disable"
```

Le nom `likomi_one_test` ci-dessus est un exemple de base dédiée : la base doit exister avant l’exécution. N’utilisez pas la base persistante `likomi_one` du Docker Compose, une base de production, ni une URL dont la cible n’est pas formellement identifiée.

Le test :

1. vérifie le nom de la base avant toute connexion;
2. se connecte et vérifie PostgreSQL;
3. crée un schéma temporaire au nom aléatoire;
4. ajoute `search_path` à une copie de l’URL, puis exécute `goose -dir bd/migrations postgres <url-du-schéma> up`;
5. vérifie les migrations avec le repository pgx/sqlc et l’authentificateur applicatif;
6. supprime uniquement le schéma temporaire qu’il a créé, avec `CASCADE`.

Il ne supprime, ne réinitialise et ne migre pas le schéma public de la base. Il ne crée ni ne supprime la base PostgreSQL elle-même. La connexion à une URL non-URI ou à une base dont le nom ne satisfait pas la garde est refusée.

## Exécution locale

Depuis la racine `likomi-one-backend` :

```powershell
go test -v ./internal/modules/identite/infrastructure/postgres -run TestRepositoryPostgreSQL
```

Sans `IDENTITE_TEST_DATABASE_URL`, ce test est **ignoré**, et non réussi. La suite ordinaire peut être lancée séparément :

```powershell
go test ./...
go vet ./...
go build ./...
```

## Scénarios couverts

### PostgreSQL et repository

- toutes les migrations Goose existantes dans le schéma isolé;
- lecture d’utilisateur, rôles, préférences et sessions selon les assertions du test repository;
- session inconnue et révocation par un propriétaire différent;
- compte supprimé logiquement refusé par l’authentificateur;
- jeton de test stocké sous forme SHA-256 hexadécimale, jamais en clair;
- session active après reconnexion avec un nouveau pool;
- session révoquée refusée après reconnexion avec un nouveau pool.

La reconnexion des pools vérifie la persistance PostgreSQL et simule la perte/recréation de connexion. Elle ne lance pas un processus HTTP distinct et ne prouve donc pas un redémarrage réel du serveur API.

### Authentification et HTTP

- les tests unitaires couvrent jeton Bearer absent, en-têtes dupliqués, session invalide, principal invalide, compte supprimé, expiration/révocation et erreurs techniques;
- le test PostgreSQL traverse le middleware `RequireSession` avec l’authentificateur et le repository réels, puis vérifie le principal dans le contexte HTTP;
- le jeton inconnu est refusé avec `401` et sans divulgation du secret.
- le routeur réel accepte les méthodes et chemins de santé et OTP déclarés.

### Autorisation

- les tests unitaires vérifient refus sans politique, principal absent/invalide, erreurs de politique et autorisation avant lecture;
- les politiques métier réelles ne sont pas présentes. Les règles parent-enfant, propriétaire de profil, établissements, fichiers, cours et évaluations ne sont pas attribuées par rôle et restent à définir par leurs modules.

## Non couvert / décisions en attente

- aucun test de mot de passe : aucun mot de passe ni stockage correspondant n’existe, et l’interdiction antérieure est conservée;
- aucun test de livraison SMS vers un vrai téléphone dans la suite automatisée;
- aucun test OTP PostgreSQL dédié n’est exécuté sans base dédiée; les tests applicatifs/HTTP restent indépendants de PostgreSQL;
- aucun test de consultation d’un profil avec une politique PostgreSQL réelle : il n’existe pas encore de politique métier de profil approuvée;
- aucun test de redémarrage réel du serveur HTTP;
- aucun test PostgreSQL n’est exécuté si l’URL dédiée, le CLI Goose ou les droits de schéma manquent.

Le secret et la session sont créés par SQL dans le test pour exercer les composants existants; cela ne simule ni ne remplace un parcours de création de session de production.

## Tests de concurrence

Les mises à jour des tentatives et la consommation OTP sont atomiques en PostgreSQL ; les tests applicatifs vérifient les courses simulées. Il n'y a pas de test PostgreSQL de charge concurrente dans cette suite. Pour activer le détecteur de courses sous Windows, un compilateur C compatible doit être installé et `CGO_ENABLED=1`; puis lancer :

```powershell
$env:CGO_ENABLED = "1"
go test -race ./internal/commun/autorisation ./internal/modules/identite/...
```

Sans toolchain C, le test race est indisponible et doit être rapporté comme non exécuté, pas comme réussi.

## Résultats de l’environnement d’audit

Au moment de la vérification :

- Go disponible;
- CLI Goose et sqlc disponibles;
- `psql`, `pg_isready` et Docker absents;
- `IDENTITE_TEST_DATABASE_URL` absente;
- `localhost:5432` répond, mais l’instance/base n’est pas identifiée.

En conséquence, aucune migration et aucune opération PostgreSQL n’a été exécutée durant cet audit. Les commandes unitaires et les commandes globales Go doivent être rapportées avec leurs résultats réels après les modifications.

## Sandbox eSMS Africa

Le test `TestESMSAfricaSandbox` est désactivé par défaut. Pour l'exécuter, suivre [la procédure eSMS](documentation/ESMS_AFRICA.md) et fournir explicitement `ESMS_RUN_SANDBOX_TEST=true`, `ESMS_ENVIRONMENT=test`, une clé `esms_test_` et `ESMS_SANDBOX_PHONE`. Le test ne doit jamais être configuré avec une clé LIVE. Les clés de test simulent le transport sans SMS réel ni débit ; le parcours OTP complet est vérifié séparément avec un fournisseur simulé.
