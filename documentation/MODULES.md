# Modules métier

Les douze modules sont des frontières de code et de propriété des règles métier, pas des fonctionnalités déclarées terminées. Chacun suit la même structure :

```text
internal/modules/<module>/
  module.go
  domain/
  application/
  infrastructure/postgres/
  transport/http/
```

`module.go` expose uniquement les points nécessaires à la composition. Les couches sont créées au fur et à mesure des besoins réels; aucune implémentation vide ou donnée fictive n'est attendue.

| Module | Responsabilité | Tables du schéma principalement concernées |
|---|---|---|
| `identite` | Profils, rôles, sessions et contrats d'identité. Le parcours de connexion/récupération reste à décider. | `users`, `user_roles`, `auth_sessions` |
| `etablissements` | Écoles, classes, enseignants et inscriptions. | `schools`, `classes`, `class_teachers`, `class_memberships` |
| `programmes_scolaires` | Matières, chapitres et parties de programme. | `class_subjects`, `syllabus_chapters`, `syllabus_parts` |
| `apprentissage` | Leçons, contenu de cours, exercices et devoirs. | `lessons`, `lesson_content_items`, `exercises`, `exercise_drafts`, `exercise_answers`, `homework`, `homework_status` |
| `evaluations` | Évaluations, sujets d'évaluation, notes et publication. | `assessments`, `assessment_topics`, `evaluations`, `grades` |
| `presences` | Séances d'appel, états de présence et absences. | `attendance_sessions`, `attendance_records`, `absences` |
| `famille` | Consentements et liens parent-enfant. | `parental_consents`, `parent_child_links` |
| `communication` | Actualités ciblées, pièces jointes, lectures, notifications et préférences. | `news`, `news_targets`, `news_files`, `news_reads`, `notifications`, `push_devices`, `notification_settings` |
| `fichiers` | Métadonnées et opérations de stockage privé des fichiers. | `files`, `stored_documents` |
| `identite` (sac) | Le sac du professeur est servi par `identite` pour rester avec les autres routes professeur et réutiliser le principal authentifié; l'adaptateur de stockage reste technique (`plateforme/stockage`). | `sac_documents`, `sac_playlists`, `sac_playlist_documents` |
| `identite` (sources de cours) | Import des PDF et images, extraction OCR via `infrastructure/mistral`, correction et validation du texte, rattachement au cours. Le fichier original réutilise `files`; l'adaptateur OCR reste technique et n'expose jamais la clé. | `course_sources`, `files`, `courses` |
| `apprentissage_autonome` | Emploi du temps personnel, rappels, enregistrements et cartes mémoire. | `solo_timetable_entries`, `reminders`, `recordings`, `recording_moments`, `flashcards`, `flashcard_reviews` |
| `integrations` | Connexions à des fournisseurs externes et synchronisation. | `connectors` |
| `assistance` | Réception et pièces jointes des signalements; toute assistance automatisée future nécessitera une décision distincte. | `reports`, `report_files` |

Cette table indique une propriété logique initiale; elle ne modifie pas les clés étrangères ou le schéma. Les relations de données n'autorisent pas un module à ouvrir le repository d'un autre module.

## Contrats entre modules

- Les interactions synchrones passent par une interface publique explicite, définie du côté du consommateur ou dans un petit contrat partagé stable.
- Les données échangées sont des DTO/valeurs de contrat, jamais des entités privées ni des types générés par sqlc.
- Les événements ne sont introduits que si un cas d'usage asynchrone concret existe. Aucun broker ni Redis n'est imposé.
- La composition des implémentations est réalisée par le processus API ou worker.
- Pas d'import latéral entre packages internes des modules, pas d'appel HTTP d'un module vers les handlers d'un autre, pas de cycle.
- La plateforme ne connaît ni les modules ni leurs règles métier.

## Règles d'architecture interne

- `domain/` : invariants, entités, value objects, erreurs métier; aucune dépendance technique.
- `application/` : cas d'utilisation, ports, commandes/requêtes, coordination transactionnelle.
- `infrastructure/postgres/` : adaptateurs pgx/sqlc qui implémentent les ports du module.
- `transport/http/` : routes, handlers, DTO externes, validation de transport et traduction des erreurs vers HTTP.
- `module.go` : composition publique minimale; aucun dépôt privé exporté.

Les README locaux dans les couches indiquent déjà les premières responsabilités. L'ajout d'une entité, route, repository ou requête se fait uniquement avec un besoin validé et les tests associés.
