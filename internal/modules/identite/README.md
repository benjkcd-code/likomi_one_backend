# Module identite

## Structure

```text
identite/
  module.go
  domain/             UserID, Role, User, Preferences, Session et règles pures
  application/        Ports, DTO internes et cas d'utilisation
  infrastructure/
    postgres/         Repository pgx utilisant les queries sqlc
  transport/
    http/              Routes et handlers (aucune route métier pour l'instant)
```

Le domaine ne dépend que de la bibliothèque standard. L'application dépend du domaine et de ports; le repository pgx/sqlc implémente ces ports dans l'infrastructure. Le transport HTTP reste vide de routes métier jusqu'à validation des parcours.

## Schéma réel audité

Les migrations définissent les éléments suivants :

- `account_role`: `student`, `teacher`, `parent`, `solo`.
- `users`: `id`, `first_name`, `last_name`, `phone`, `email`, `birth_date`, `terms_accepted_at`, `profile_file_id`, `public_link_code_hash`, `public_link_code_expires_at`, `deleted_at`, `created_at`, `updated_at`.
- `user_roles`: paire `(user_id, role)` comme clé primaire, avec `created_at`.
- `student_preferences`: `user_id`, `last_subject_id`, `learning_style jsonb`, `updated_at`.
- `auth_sessions`: `id`, `user_id`, `token_hash`, `expires_at`, `revoked_at`, `created_at`.
- `files`: appartient au module `fichiers`; `users.profile_file_id` est une FK vers `files.id`, et `files.owner_user_id` référence `users.id`.

Les comptes n'ont pas de colonne `status`; le seul champ d'état disponible est `deleted_at`. L'email est unique sans tenir compte de la casse et le téléphone est unique lorsqu'il est présent. La table utilisateur exige téléphone ou email et impose la cohérence du code de lien public et de son expiration.

La source examinée est `../likomi-one-main/database/schema.sql`. Les migrations réelles `001_foundation_users.sql` et `002_sessions_classes.sql` sont la base des détails ci-dessus. Aucune migration n'est modifiée par ce module.

## Interfaces et autorisation

- `ProfileReader` lit une projection domaine; `ProfileAccessAuthorizer` est obligatoire pour la consultation, reçoit le principal authentifié complet et doit refuser avant que le repository soit appelé.
- `ProfileFileReferenceAuthorizer` est le port applicatif à utiliser lors d'une future mise à jour de `profile_file_id`; l'identité ne doit pas interroger le repository de fichiers. Sa politique d'accès au fichier reste à définir avec le module `fichiers` avant tout use case de mutation.
- `RoleRepository`, `PreferencesRepository` et `SessionRepository` définissent des ports minimaux pour des use cases futurs.
- `ChildAccessAuthorizer` est l'unique contrat public par lequel les autres modules pourront demander l'autorisation parent-enfant; il reçoit le principal authentifié (pas un identifiant parent fourni par le client), valide l'identifiant cible puis délègue au port injecté, sans exposer de repository.
- Le contrat parent-enfant n'a pas d'implémentation tant que la cohérence entre `parent_child_links` et `parental_consents` n'est pas décidée. Ne pas autoriser un accès sur la seule présence d'un `consent_id`.
- Les fichiers de profil sont référencés par leur identifiant. Le module identité ne lit ni ne supprime le stockage; toute opération de fichier relève du module `fichiers`.

`plateforme` fournit le pool pgx, l'HTTP partagé, la journalisation et l'observabilité HTTP. La validation des sessions relève de l'application identité; l'extraction HTTP du Bearer reste dans `transport/http`. Le middleware ne journalise pas le secret et les erreurs de dépendance sont renvoyées sous une forme générique sans message d'erreur interne.

`application.AuthenticateSession` calcule l'empreinte SHA-256 hexadécimale d'un secret Bearer opaque, recherche la session par cette empreinte, vérifie expiration/révocation, relit le compte et ses rôles, puis produit un principal limité à l'identifiant utilisateur, l'identifiant de session et les rôles validés. Un compte avec `deleted_at` renseigné est immédiatement refusé. Les erreurs d'authentification ont une réponse HTTP générique; une indisponibilité technique produit `503`, sans exposer l'erreur interne.

`application.RevokeOwnSession` prend le propriétaire depuis le principal authentifié et délègue la révocation au repository, qui impose la paire `(session_id, user_id)`. L'identifiant de cible seul ne suffit donc pas pour révoquer une session appartenant à un autre compte.

Le contrat commun `internal/commun/autorisation` décrit les requêtes de politique (sujet, rôles, action, ressource, contexte) et leur évaluation fail-closed. Il n'attribue aucun droit à un rôle; les politiques et leurs erreurs d'accès aux profils, sessions ou relations restent propres aux modules.

Le format de stockage attendu pour tout futur émetteur est l'hexadécimal minuscule de SHA-256 du secret brut. Le secret doit être aléatoire et à forte entropie; comme l'émission initiale, la vérification d'identité et la durée de vie restent à décider, aucun émetteur, endpoint de connexion ou renouvellement n'est fourni. Le middleware Bearer est composable, mais aucune route métier n'est protégée tant qu'il n'y a pas de route métier enregistrée. L'API n'est donc pas déclarée authentifiée de bout en bout.

Les requêtes persistées sont dans `bd/requetes/identite/identite.sql`, générées par sqlc dans `internal/plateforme/base_de_donnees/genere`, puis consommées exclusivement par `infrastructure/postgres`. Elles couvrent l'utilisateur, les rôles, les préférences et les sessions. La projection applicative de profil exclut les coordonnées et la date de naissance; l'adaptateur ne retourne aucun hash de lien public ou de session. La révocation pose `revoked_at` une seule fois (`COALESCE(revoked_at, now())`) et est limitée au propriétaire; un identifiant absent ou appartenant à un autre utilisateur produit `ErrSessionNotFound`.

Pour les tests PostgreSQL, définir explicitement `IDENTITE_TEST_DATABASE_URL` vers une base isolée dont le nom vaut `test` ou se termine par `_test`; ne pas utiliser `DATABASE_URL`. Sans cette variable, le test d'intégration est ignoré.

## Décisions non prises

- **Première connexion / création du compte** — Options : provisionnement par un administrateur autorisé (simple, mais demande un processus d'administration auditable); invitation vérifiée (s'appuie sur le parcours métier d'invitation et ne doit pas devenir un OTP d'authentification); fournisseur d'identité externe (délègue la vérification, avec dépendance et intégration supplémentaires). Recommandation : ne rien émettre tant qu'un parcours métier et un acteur autorisé ne sont pas validés. Décision requise.
- **Vérification initiale de l'identité** — Options : contrôle manuel par un administrateur (risque d'erreur humaine); preuve via un établissement ou une relation parent-enfant autorisée (nécessite des règles de données et de consentement); fournisseur externe avec identité vérifiée (dépend de son niveau d'assurance et de sa disponibilité). Recommandation : définir l'autorité de preuve par type de compte avant toute création de session. Décision requise.
- **Récupération sur un nouvel appareil** — Options : assistance administrative avec vérification d'identité (charge opérationnelle et risque d'usurpation si procédure faible); récupération via le fournisseur d'identité (dépendance externe et politiques de celui-ci); réassociation par un établissement/personne responsable selon une relation autorisée (nécessite des règles métier). Recommandation : aucun lien/code de récupération local avant une politique approuvée. Décision requise.
- **Durée de session** — Options : expiration absolue fixe (simple à expliquer et vérifier); expiration glissante avec renouvellement (meilleure continuité mais nécessite rotation et détection de rejeu); session sans expiration pratique (risque élevé en cas de vol). La base impose `expires_at`; aucune durée n'y est définie. Recommandation : expiration absolue bornée, sans choisir ici sa valeur. Décision requise : durée concrète.
- **Renouvellement** — Options : aucun renouvellement automatique (réauthentification selon le futur parcours); renouvellement avec rotation, révocation de l'ancien secret et détection de rejeu; prolongation du même secret (plus simple, mais augmente l'impact d'un vol). Recommandation retenue provisoirement : aucun renouvellement automatique tant que la durée et la rotation ne sont pas validées. Décision requise avant toute émission.
- **Sessions simultanées** — Options : nombre non plafonné (confort, plus grande surface de vol); une seule session (sécurité simple mais pénalise plusieurs appareils); plafond configurable (compromis, nécessite définition d'une politique d'éviction). Recommandation : définir un plafond après validation des usages appareils; ne pas révoquer implicitement une session existante. Décision requise.
- **Attribution des rôles** — Options : administrateurs autorisés (audit requis); processus institutionnel approuvé (règles spécifiques par rôle); auto-attribution (risque d'élévation de privilèges, déconseillée). Recommandation : aucune auto-attribution; exiger un acteur ou workflow explicitement autorisé. Décision requise. L'ENUM actuel reste limité à `student`, `teacher`, `parent`, `solo`.
- **Compte supprimé** — Options : refuser immédiatement toute authentification (implémenté, sur `deleted_at`); maintenir les sessions jusqu'à expiration (risque d'accès après suppression); révocation persistée et refus immédiat (meilleure traçabilité, exige une opération de suppression transactionnelle). Décision retenue pour cette mission : refus immédiat; prévoir aussi la révocation persistée lors de la définition du processus de suppression.
- Politique d'accès aux profils autres que le propriétaire.
- Permissions associées aux rôles et conditions de révocation/attribution.
- Conditions de consentement parental requises pour autoriser l'accès à un enfant.
- Sémantique de mise à jour des coordonnées, préférences et champ `deleted_at`.

Aucun mot de passe, OTP, endpoint fictif ou nouvelle table n'est ajouté. Le renouvellement automatique est désactivé tant qu'une politique n'est pas approuvée.
