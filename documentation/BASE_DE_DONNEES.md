# Base de données

PostgreSQL est accédé par un pool `pgxpool`, créé dans `internal/plateforme/base_de_donnees`. Le pool est fermé à l'arrêt. L'API peut démarrer même si PostgreSQL est momentanément indisponible; `/api/v1/health/ready` effectue un ping borné et retourne `503` si la base ne répond pas.

## Migrations

Goose applique les migrations dans `bd/migrations`. Le schéma initial est réparti en sept migrations métier, complétées par des migrations techniques et des évolutions numérotées. `bd/database/schema.sql` est le schéma utilisé par sqlc et doit refléter l'état du schéma après les migrations documentées; il ne remplace jamais une migration ni l'audit des éventuelles sources de schéma partagées. Ne pas prétendre qu'une base est installée sans exécution réelle.

```powershell
$env:DATABASE_URL = "postgres://likomi:likomi@localhost:5432/likomi_one?sslmode=disable"
goose -dir bd/migrations postgres $env:DATABASE_URL up
```

Les migrations déjà appliquées sont immuables; toute évolution reçoit un nouveau numéro.

## Migration 00034 — consentement parental QR

`00034_parental_consent_qr.sql` rend le contact parent facultatif (le nouveau parcours n'envoie pas de SMS), invalide les demandes SMS en attente, permet d'archiver une demande remplacée, ajoute les champs d'attestation indépendante (`parent_child_links.verified_at` et `verification_method`) et conserve l'historique des décisions dans `parental_consent_decisions`. Les deux champs d'attestation doivent être renseignés par une procédure de vérification externe avant qu'un parent puisse accepter ou refuser. Cette migration ne valide aucun lien préexistant automatiquement.

Les demandes QR expirent au bout de 24 heures. Le statut `expired` est calculé à la lecture depuis `expires_at` et n'est pas persisté comme une décision. L'empreinte SHA-256 est stockée dans `parental_consents.invite_token_hash`; la référence claire est renvoyée une seule fois.

## Migration 00022 — notes de classe

`00022_class_announcements.sql` ajoute les types d'annonce `late` et `homework`, ainsi que `news.expires_at`. Les cibles déjà enregistrées sans rôle restent visibles aux élèves comme auparavant; les nouvelles notes enregistrent un `news_targets` par rôle sélectionné (`student` et/ou `parent`). L'expiration est appliquée à la lecture de l'agenda élève. La base doit appliquer cette migration avant le déploiement du backend qui écrit ces nouveaux types et la date d'expiration.

## Migration 00023 — documents associés à une classe

`00023_class_sac_documents.sql` crée `class_sac_documents` pour conserver, par professeur et par classe, la sélection ordonnée des documents appartenant à son Sac. La suppression d'un document du Sac détache automatiquement ses associations. Ce lien ne distribue pas le document aux élèves; l'accès élève reste lié à la publication d'un cours.

## Migration 00027 — préférences de partage des documents

`00027_teacher_class_document_sharing.sql` conserve, par classe et par professeur, la matière optionnelle, les publics sélectionnés et une durée autorisée (24, 48, 168 ou 336 heures). Les préférences sont privées au professeur : cette migration et les routes associées ne publient aucun document aux élèves ou à leurs parents. Une classe sans configuration renvoie des valeurs par défaut sans créer de ligne.

## Migration 00013 — cours préparés par le professeur

`00013_teacher_courses.sql` ajoute le contenu structuré créé dans l'écran « Mes cours » :

| Table | Rôle |
|---|---|
| `courses` | un cours par classe, avec son titre, son statut (`draft` / `published`) et sa date de validation |
| `course_sections` | les sections ordonnées d'un cours |
| `course_blocks` | les blocs d'une section : `heading`, `paragraph`, `image`, `pdf`, `link`, `exercise` |

Un cours appartient à une classe (`class_id`) et à son auteur (`created_by`). La suppression d'une section supprime ses blocs en cascade. Les contraintes `CHECK` limitent le titre à 200 caractères, `body` est le texte du bloc, `attachment` le nom du fichier joint et `answer` le corrigé d'un exercice.

## Migration 00014 — sac du professeur
`00014_teacher_sac.sql` ajoute le contenu de la page « Mon sac » :

| Table | Rôle |
|---|---|
| `sac_documents` | un document du sac : typé `cours` ou `exercice`, avec son texte, son résumé IA, un rattachement facultatif à une classe, une référence facultative au fichier privé (`files`) et une date de synchronisation |
| `sac_playlists` | une playlist nommée par professeur, nom unique |
| `sac_playlist_documents` | la sélection ordonnée des documents d'une playlist |

Un document peut exister **sans fichier** (note saisie dans l'app), d'où une table dédiée : `stored_documents` exige un `file_id`. Le fichier reste dans le bucket Supabase Storage `sac`, privé; `files.storage_key` porte sa clé et aucune URL publique n'est stockée. La suppression d'un document supprime aussi sa ligne `files` et l'objet du bucket.

## Migration 00015 — codes de connexion

`00015_login_codes.sql` ajoute `login_codes` : un code à 6 chiffres par demande, avec l'empreinte SHA-256, l'expiration (10 minutes), la date de consommation et le nombre d'essais. Aucun mot de passe n'est stocké nulle part. Un code consommé ne peut pas resservir, et 5 essais invalides bloquent la demande.

## Migration 00016 — codes de reconnexion professeur

`00016_teacher_login_codes.sql` ajoute `teacher_login_codes` : les codes à 8 caractères remis par l'administrateur à un professeur déjà inscrit. `00035_teacher_login_codes_permanent.sql` retire l'expiration et l'usage unique, conserve une empreinte SHA-256 unique par professeur et fait de chaque code un code permanent réutilisable jusqu'à sa prochaine régénération. Aucun lien avec `teacher_registration_codes`, qui sert à créer le compte : celui-ci sert à rouvrir une session, sans SMS.

## Découpage retenu en 7 migrations Goose

Le schéma métier source est conservé dans `../likomi-one-main/database/schema.sql` et réparti en sept migrations dans `bd/migrations`, dans l'ordre des dépendances réelles. Les migrations Goose sont ordonnées par version numérique : les fichiers `001` à `007` s'exécutent d'abord, puis `00009_initialisation_technique.sql` (version 9). Cette dernière ne contient que `SELECT 1` dans `Up` et `Down`; elle ne crée aucun objet PostgreSQL et ne dépend pas du schéma métier. Son numéro et son nom sont conservés pour ne pas modifier l'historique déjà établi. Les 7 migrations métier sont :

1. `001_foundation_users.sql` — `account_role`, `users`, `user_roles`, `student_preferences`, `files`
2. `002_sessions_classes.sql` — `auth_sessions`, `schools`, `classes`, `class_teachers`, `class_memberships`
3. `003_subjects_lessons.sql` — `class_subjects`, `syllabus_chapters`, `syllabus_parts`, `lessons`, `lesson_content_items`
4. `004_exercises_homework_evaluations.sql` — `exercises`, `exercise_drafts`, `exercise_answers`, `homework`, `homework_status`, `assessments`, `assessment_topics`, `evaluations`, `grades`
5. `005_presence_consent.sql` — `attendance_sessions`, `attendance_records`, `absences`, `parental_consents`, `parent_child_links`
6. `006_documents_news_notifications.sql` — `stored_documents`, `news`, `news_targets`, `news_files`, `news_reads`, `notifications`, `push_devices`, `notification_settings`
7. `007_personal_tools.sql` — `solo_timetable_entries`, `reminders`, `recordings`, `recording_moments`, `flashcards`, `flashcard_reviews`, `connectors`, `reports`, `report_files`

### Tableau de traçabilité des 45 tables

| Table source | Migration | Présente | Structure conservée |
|---|---|---|---|
| users | 001 | Oui | Oui |
| user_roles | 001 | Oui | Oui |
| student_preferences | 001 | Oui | Oui |
| auth_sessions | 002 | Oui | Oui |
| schools | 002 | Oui | Oui |
| classes | 002 | Oui | Oui |
| class_teachers | 002 | Oui | Oui |
| class_memberships | 002 | Oui | Oui |
| class_subjects | 003 | Oui | Oui |
| syllabus_chapters | 003 | Oui | Oui |
| syllabus_parts | 003 | Oui | Oui |
| lessons | 003 | Oui | Oui |
| lesson_content_items | 003 | Oui | Oui |
| exercises | 004 | Oui | Oui |
| exercise_drafts | 004 | Oui | Oui |
| exercise_answers | 004 | Oui | Oui |
| homework | 004 | Oui | Oui |
| homework_status | 004 | Oui | Oui |
| assessments | 004 | Oui | Oui |
| assessment_topics | 004 | Oui | Oui |
| evaluations | 004 | Oui | Oui |
| grades | 004 | Oui | Oui |
| attendance_sessions | 005 | Oui | Oui |
| attendance_records | 005 | Oui | Oui |
| absences | 005 | Oui | Oui |
| parental_consents | 005 | Oui | Oui |
| parent_child_links | 005 | Oui | Oui |
| files | 001 | Oui | Oui |
| stored_documents | 006 | Oui | Oui |
| news | 006 | Oui | Oui |
| news_targets | 006 | Oui | Oui |
| news_files | 006 | Oui | Oui |
| news_reads | 006 | Oui | Oui |
| notifications | 006 | Oui | Oui |
| push_devices | 006 | Oui | Oui |
| notification_settings | 006 | Oui | Oui |
| solo_timetable_entries | 007 | Oui | Oui |
| reminders | 007 | Oui | Oui |
| recordings | 007 | Oui | Oui |
| recording_moments | 007 | Oui | Oui |
| flashcards | 007 | Oui | Oui |
| flashcard_reviews | 007 | Oui | Oui |
| connectors | 007 | Oui | Oui |
| reports | 007 | Oui | Oui |
| report_files | 007 | Oui | Oui |

### Dépendances principales

- `users` est la racine de la plupart des tables.
- `files` est créé avec une référence vers `users`, puis `users.profile_file_id` est ajouté après création pour gérer la dépendance circulaire.
- `student_preferences.last_subject_id` est ajouté après `class_subjects` pour éviter une dépendance circulaire.
- `class_subjects` est la racine du noyau pédagogiques : `syllabus_chapters`, `syllabus_parts`, `lessons`, `exercises`, `homework`, `assessments`.
- `attendance_records` et `parental_consents` sont créés dans le module de présence/consentement, puis les tables qui leur font référence sont ajoutées.
- `news` et `notifications` dépendent des utilisateurs, classes et fichiers référencés; les migrations les créent après ces fondations.
- `flashcards`, `connectors`, `reports` sont migrés dans le module personnel et outils externes.

### Types PostgreSQL conservés

- `account_role`
- `class_membership_status`
- `consent_status`
- `lesson_status`
- `attendance_status`
- `news_kind`

### Décisions métier et points non résolus

- Aucun mécanisme d'authentification n'est ajouté : pas de mot de passe, pas d'OTP, pas de code de réinitialisation.
- Les règles métier de l'audit restent à valider avant toute mise en production : `score <= max_score`, `absence` vs `attendance_status`, cohérence `parent_child_links`/`parental_consents`, entropie des codes de classe et de présence.
- Le code métier `join_code_hash` et l'empreinte de présence restent des éléments métier, pas des mécanismes d'authentification.
- Les `ALTER TABLE` de dépendance circulaire sont conservés à l'endroit où la table cible existe déjà.

## sqlc

`sqlc.yaml` lit le schéma depuis `bd/database/schema.sql`, les requêtes d'identité depuis `bd/requetes/identite`, et génère le package `pgx/v5` sous `internal/plateforme/base_de_donnees/genere`. Les prochains modules devront ajouter leurs propres chemins de requêtes à la configuration; leurs adaptateurs PostgreSQL restent privés au module. Les types générés sont des détails de persistance et ne sont pas des contrats inter-modules. Les requêtes d'identité couvrent les projections utilisateur, les rôles, les préférences, les sessions, les cours du professeur (`bd/requetes/identite/cours.sql`) et le sac (`bd/requetes/identite/sac.sql`).

## Transactions

Les cas d'utilisation coordonnent une transaction via un port défini côté application. Les adaptateurs PostgreSQL utilisent le contexte, propagent les erreurs et ne convertissent pas une erreur en résultat de succès.

## Audit statique du schéma métier

L'audit statique du schéma source `../likomi-one-main/database/schema.sql` a recensé 45 tables et n'a trouvé aucune référence de clé étrangère vers une table inexistante. Le découpage correspondant est présent dans les sept migrations métier. Cet examen de cohérence n'est pas une validation d'exécution par PostgreSQL : les points suivants demandent encore une décision métier avant d'ajouter des contraintes ou de modifier le modèle.

### À résoudre avant une migration métier

1. **Empreintes des codes à faible entropie.** Les codes de classe ont un format court dans le contrat API, et le code de présence est à 4 chiffres (`classes.join_code_hash`, `attendance_sessions.code_hash`). Un hachage ordinaire de ces valeurs peut être testé hors ligne après une fuite de base. Utiliser une empreinte HMAC avec une clé détenue par le serveur, ou une représentation suffisamment aléatoire; limiter aussi les essais côté API. Les jetons d'invitation et de session doivent avoir une entropie élevée.
2. **Relations inter-classes non garanties par les clés étrangères simples.** Une matière, son chapitre et une leçon sont référencés séparément (`class_subjects`, `syllabus_chapters`, `lessons`); de même un devoir peut référencer une leçon ou un exercice d'une autre matière. Les notes peuvent viser un élève sans inscription dans la classe de l'évaluation, les présences sans inscription à la classe du cours, et un enseignant non membre de la classe peut être référencé comme enseignant d'une matière. Décider quels invariants doivent être garantis par des clés étrangères composites ou par des validations transactionnelles de l'application.
3. **Consentement et lien parent-enfant non liés de façon cohérente.** `parent_child_links.consent_id` peut référencer un consentement d'un autre parent/enfant ou encore en attente/refusé; `parental_consents.parent_user_id` ne garantit pas la cohérence avec le parent/contact associé au lien. Définir les transitions autorisées et garantir dans la transaction d'acceptation que le consentement concerne bien le parent et l'enfant liés.
4. **Note plafonnée absente.** `grades.score` impose une note positive ou nulle, mais aucune règle ne vérifie `score <= evaluations.max_score`. Ajouter une validation transactionnelle ou une contrainte déclenchée adaptée au modèle choisi.
5. **Absence incompatible avec le statut de présence possible.** `absences` peut référencer un `attendance_records` dont le statut est `present` ou `late`. Définir si cette table ne concerne que les absences; sinon préciser la règle de justification et l'appliquer à l'écriture.

### Décisions de modèle et d'exploitation

- Les suppressions en cascade depuis `users` effacent des réponses, notes, liens familiaux et traces d'activité. Confirmer les exigences de conservation, d'audit et d'effacement des données de mineurs avant de figer ces actions.
- Les contraintes de compte n'écartent pas les chaînes vides et ne normalisent pas les numéros/e-mails; définir une normalisation unique à l'écriture avant de dépendre de l'unicité.
- `updated_at` est rempli à la création mais n'est pas rafraîchi automatiquement; convenir si chaque commande SQL le met à jour ou si un mécanisme PostgreSQL commun est requis.
- Le ciblage d'actualité autorise certains assemblages de `class_id`, `user_id` et `role`, et ne déduplique pas les cibles logiquement identiques. Fixer la sémantique du ciblage et ses règles d'unicité.

Lors de la vérification d'architecture, PostgreSQL, `pg_isready` et Docker n'étaient pas disponibles. L'exécution sur une base isolée, les contraintes réelles, les plans d'index et le comportement des suppressions restent donc à vérifier contre la version PostgreSQL cible. La couverture statique ne remplace pas cette exécution.
