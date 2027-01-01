# API HTTP

L'API utilise REST/JSON et le préfixe versionné `/api/v1`. La spécification source est `api/specification_openapi.yaml`.

## Santé

- `GET /api/v1/health/live` renvoie `200 {"status":"ok"}` si le processus fonctionne.
- `GET /api/v1/health/ready` renvoie `200 {"status":"ready"}` si PostgreSQL répond, sinon `503 {"status":"not_ready"}`. Aucun détail interne ni secret n'est renvoyé.

## Comptes

- `POST /api/v1/accounts` crée un compte élève avec prénom, nom, date de naissance, un téléphone ou un e-mail, et l'acceptation des conditions.
- Le rôle `student` est affecté par le serveur. Le client ne peut pas envoyer de rôle ni de code de matière à cette étape.
- La réponse `201` contient une session Bearer élève valable 7 jours (`access_token`, `token_type`, `expires_at`). Le jeton est stocké côté serveur sous forme d'empreinte et doit être traité comme un secret par le client.
- La coordonnée n'est pas vérifiée par cet endpoint. La session authentifie le compte créé, mais ne prouve pas la propriété du téléphone ou de l'e-mail; aucun contrôle de vérification de coordonnée ou de consentement parental n'est appliqué par ce parcours.
- La réponse `409 contact_unavailable` est volontairement générique. Les erreurs ne renvoient ni les coordonnées ni les détails PostgreSQL.
- `POST /api/v1/accounts/teachers` crée un compte professeur uniquement avec un code individuel valide, non expiré et non utilisé. Le compte, son rôle `teacher`, son rattachement à l'établissement, la consommation du code et l'émission d'une session Bearer valable 7 jours sont effectués dans la même instruction atomique. Un code inconnu, expiré ou déjà utilisé renvoie `422 teacher_code_invalid`; aucun compte n'est créé.
- La réponse de création inclut l'identifiant et le nom de l'établissement associé au code afin que le profil puisse afficher les informations réelles après inscription.
- Les codes de 8 caractères sont conservés sous forme d'empreinte SHA-256. Un administrateur les émet avec `go run ./cmd/teacher-code -school-id <UUID>` : `DATABASE_URL` est lu dans l'environnement, ou à défaut dans `.env` (`-env-file`). Le code clair n'est affiché qu'une fois et doit être remis directement au professeur. La durée par défaut est de 90 jours et peut être réglée avec `-valid-for`.
- L'endpoint professeur accepte au maximum 5 requêtes par adresse cliente sur une fenêtre de 15 minutes et renvoie `429 teacher_registration_rate_limited` avec `Retry-After` lorsque la limite est dépassée. Le limiteur est en mémoire par instance; en cas de déploiement avec plusieurs instances API, le remplacer par un limiteur partagé avant la mise à l'échelle. `TRUST_PROXY_HEADERS=true` ne doit être activé que si l'API est inaccessible directement et que le proxy inverse est de confiance; les fichiers Docker Compose fournis placent l'API derrière Caddy.
- Le jeton de session n'est renvoyé qu'une fois. L'application cliente doit le traiter comme un secret et le transmettre uniquement dans l'en-tête `Authorization: Bearer ...`; il est stocké côté serveur sous forme d'empreinte.
- `GET /api/v1/teachers/dashboard?date=YYYY-MM-DD` exige cette session et le rôle `teacher`. Il retourne les classes affectées au compte et leurs effectifs, ainsi que les cours non annulés prévus ce jour-là dans le fuseau `Africa/Brazzaville`. Les listes sont vides lorsque le professeur n'a pas encore de classe ou de cours; aucun exemple de maquette n'est renvoyé.

## Cours du professeur

- `GET /api/v1/teachers/courses` exige la session et le rôle `teacher`. Il renvoie `{"courses":[...]}` avec, pour chaque cours, son identifiant, sa classe, son titre, son statut (`draft` ou `published`) et l'arbre complet de ses sections et blocs. Les cours sont triés du plus récemment modifié au plus ancien.
- `POST /api/v1/teachers/courses` crée un cours rattaché à une classe que le professeur a en charge (classe titulaire ou matière). Le corps contient `class_id`, `title`, `validated` et `sections`. Le cours, ses sections et ses blocs sont écrits dans une seule transaction.
- `PUT /api/v1/teachers/courses/{courseId}` remplace le titre et tout le contenu d'un cours possédé par le professeur. Les sections et les blocs précédents sont supprimés; la date de première validation est conservée.
- Un bloc est `heading`, `paragraph`, `image`, `pdf`, `link` ou `exercise`; `text` porte le contenu, `attachment` le nom du fichier joint et `answer` le corrigé. Les limites (200 caractères pour un titre, 30 sections, 100 blocs par section) sont vérifiées côté serveur et renvoient `400 invalid_request`.
- Les erreurs `403 class_not_assigned` et `404 course_not_found` ne révèlent pas l'existence d'une classe ou d'un cours appartenant à un autre professeur.
- `GET /api/v1/students/me/courses` exige une session et le rôle `student`. Il renvoie les cours publiés des classes auxquelles l'élève est activement rattaché, avec les sections et le contenu des blocs, mais sans les corrigés. Les demandes en attente et les cours en brouillon ne sont pas visibles.
- `GET /api/v1/students/me/notebook` exige une session et le rôle `student`. Il renvoie `today`, le nom de la classe la plus récemment rejointe, ses matières (`subject`, `teacher`) et l'accès (`full` ou `awaiting_teacher`). Chaque chapitre inclut `completed_subchapter_dates`, une correspondance des sous-chapitres terminés à leur date de réalisation (`YYYY-MM-DD`), et `documents` : les fichiers attachés par le professeur à ce chapitre (`id`, `title`, `file_name`, `mime_type`). Sans classe, `class_name` est vide et `subjects` est vide. Les cours publiés et l'emploi du temps détaillé sont lus par leurs endpoints dédiés.
- `GET /api/v1/students/me/chapters/{chapterId}/documents/{documentId}` exige une session élève et une adhésion active à la classe du chapitre. Il redirige vers une URL temporaire privée du fichier associé; les documents non attachés à ce chapitre ne sont pas accessibles.
- `GET /api/v1/students/me/subjects/{subjectId}/class-documents` renvoie les documents du Sac partagés par le professeur pour cette matière, y compris les documents texte sans fichier. Les documents explicitement partagés respectent les destinataires et la durée configurée. Les documents téléversés directement dans l'espace d'une classe sont visibles à ses élèves actifs pour chacune de leurs matières; dans les deux cas, l'adhésion doit être active.
- `GET /api/v1/students/me/subjects/{subjectId}/class-documents/{documentId}` redirige vers une URL temporaire du stockage privé après avoir revérifié l'adhésion et l'autorisation correspondante. Le lien ne permet pas d'ouvrir un document d'une classe étrangère ou qui n'est pas accessible à l'élève.
- `GET /api/v1/students/me/today-lessons` renvoie les cours et les chapitres du jour pour le cahier élève. Chaque élément `syllabus_items` inclut `completed_subtitles_on`, qui associe les sous-titres terminés à leur date de réalisation (`YYYY-MM-DD`).
- `GET /api/v1/students/me/schedule` exige une session et le rôle `student`. Il renvoie les créneaux récurrents des matières des classes où l'élève est activement rattaché (`class_id`, `class_name`, `subject`, `teacher`, `weekday` ISO 1=lundi à 7=dimanche, `time`, `room`). `time` doit être une plage valide, par exemple `8h – 10h`; l'API la vérifie lors de l'enregistrement du syllabus. L'application filtre les créneaux pour afficher ceux d'aujourd'hui, même si aucun cours n'a encore été publié.
- `GET /api/v1/students/me/shared-class-notes` renvoie les notes partagées par les professeurs pour les matières des classes où l'élève est activement rattaché (`class_subject_id`, `class_id`, `class_name`, `subject`, `teacher`, `content`, `updated_at`). Les notes sont triées de la plus récente à la plus ancienne et restent séparées des notes personnelles de `GET /students/me/notes`.
- `GET /api/v1/students/me/changes` exige une session élève et renvoie les révisions des quatre domaines (`notes`, `documents`, `chapters`, `agenda`) pour les classes où l'élève est activement rattaché. Chaque entrée contient `class_id`, `revision` et `updated_at`; la révision d'appartenance invalide aussi l'ETag lors d'un changement d'accès. Sans `alerts_after`, `changes.alerts` contient les 50 alertes les plus récentes; avec ce curseur, il renvoie toutes les alertes ultérieures. Chaque alerte contient `id`, `type`, `message`, `created_at` et `class_id`; `changes.alerts_cursor` est le curseur à persister avec l'ETag. Les annonces programmées ne sont visibles qu'à leur date de début. `changes.tombstones` contient les suppressions et archivages avec `class_id`, `scope`, `entity_id` et `deleted_at`. Ils sont conservés sans purge automatique pour ne pas perdre les suppressions pendant une longue déconnexion. L'endpoint accepte `If-None-Match` (ETags forts/faibles, listes et `*`) et ne renvoie `304` que lorsque révisions et alertes n'ont pas changé; avec `alerts_after`, il ne renvoie `304` qu'une fois ce curseur à jour. La réponse varie par autorisation (`Vary: Authorization`) et est privée (`Cache-Control: private, no-cache, max-age=0`).

## Consentement parental par QR Code

- `GET /api/v1/students/me/parental-consent` exige une session et le rôle `student`. Le statut (`no_guardian`, `not_requested`, `pending`, `approved`, `rejected`, `expired` ou `not_my_child`) est calculé depuis PostgreSQL. `not_requested` signifie qu'un lien tuteur vérifié existe sans demande active; ignorer l'écran Flutter n'appelle aucune route et ne change aucun état.
- `POST /api/v1/students/me/parental-consent` crée une demande ou renouvelle sa référence. La réponse `201` contient `request_id`, `reference` (secret opaque de 256 bits), `status` et `expires_at` (24 heures). Seule l'empreinte SHA-256 est stockée. Une référence renouvelée invalide l'ancienne; le client ne doit jamais journaliser ou analyser la référence. Un consentement déjà accepté répond `409`.
- Le client construit le lien de la page web parentale à partir de la référence et encode ce lien dans le QR Code. Le QR ne contient aucune donnée personnelle. L'API ne fournit pas le frontend parent ni son URL de déploiement.
- `GET /api/v1/parental-consents/{reference}` affiche les informations minimales de l'élève et du consentement; une référence expirée répond `410 consent_expired`. Cette référence temporaire ne sert qu'à consulter la demande; scanner le QR ne déclenche jamais une décision.
- `POST /api/v1/parental-consents/{reference}/decision` accepte `{"decision":"accepted"}` ou `{"decision":"refused"}`. Il exige une session Bearer de rôle `parent` **et** un lien parent-enfant indépendant avec `verified_at` et `verification_method` renseignés. Les décisions sont persistées dans `parental_consent_decisions`; une répétition identique est idempotente et une décision contraire répond `409`.
- Les créations/lectures publiques/décisions sont limitées à 10 appels par adresse cliente sur 15 minutes et renvoient `429 consent_rate_limited` avec `Retry-After`. Le limiteur est en mémoire par instance; un déploiement multi-instance doit prévoir une limitation partagée. Les références ont 256 bits d'entropie et ne sont jamais journalisées par ces handlers.
- Le schéma actuel ne définit pas qui vérifie ni comment les liens parent-enfant sont établis; aucun compte parent ni mécanisme de validation administrative n'est créé par cette API. Les liens non vérifiés échouent de manière fermée (`403 verified_parent_link_required`). La procédure de vérification doit remplir les deux champs avant de rendre les décisions utilisables.
- Le consentement implémenté représente l'autorisation parentale générale de l'application. Aucun catalogue produit de permissions ni liste de routes/fonctionnalités soumises au consentement n'existe dans le dépôt; la protection de chaque fonctionnalité devra être branchée sur une politique explicite avant d'être annoncée comme active.

## Agenda élève

- `GET /api/v1/students/me/agenda?week=YYYY-Www` exige le rôle `student` et renvoie le planning du lundi au dimanche, les devoirs et les contrôles de la semaine ISO demandée. `GET /api/v1/students/me/agenda?from=<RFC3339>&to=<RFC3339>` reste disponible pour lire les `events` et `homework` d'une période croissante de 31 jours maximum (`from` inclusif, `to` exclusif). Dans les deux formats, seules les classes où l'élève est activement rattaché sont consultées.
- `events` rassemble les contrôles annoncés (`type: assessment`) et les annonces ciblées vers l'élève ou ses classes (`type: announcement`, `kind`: `room_change`, `test`, `administration`, `meeting`, `general`, `late` ou `homework`). Les annonces expirées ne sont plus renvoyées. Les contrôles incluent leurs sujets/chapter IDs; les annonces incluent leur corps et leur indicateur d'urgence.
- `GET /api/v1/students/me/class-announcements/unread-count` exige une session élève et renvoie `{"count": n}` pour les annonces actuellement visibles et ciblées vers cet élève, sans lecture correspondante dans `news_reads`.
- `POST /api/v1/students/me/class-announcements/{announcementId}/read` enregistre la lecture de l'annonce pour l'élève connecté et renvoie `204`. La répétition est idempotente. Une annonce inexistante, inactive ou qui ne cible pas l'élève renvoie `404`; le serveur n'accepte jamais un identifiant d'élève fourni par le client.
- `homework` contient les devoirs dont l'échéance tombe dans la période, avec la matière, les instructions, l'exercice ou la leçon liés, la plateforme éventuelle et l'état personnel `done`.
- `PATCH /api/v1/students/me/homework/{homeworkId}` avec `{"done":true}` ou `{"done":false}` met à jour l'état du seul élève connecté. Un devoir d'une classe non active est traité comme inexistant.
- `PUT /api/v1/teachers/classes/{classId}/subjects/{subjectId}/syllabus` remplace atomiquement les chapitres et l'emploi du temps hebdomadaire d'une matière. Les créneaux acceptent un jour ISO de 1 (lundi) à 7 (dimanche), au plus un par jour; la durée, la salle et le format des heures sont validés.
- `POST /api/v1/teachers/classes/{classId}/subjects/{subjectId}/homework` crée un devoir avec `title`, `due_at` (RFC3339 obligatoire), `instructions`, `exercise_id`, `lesson_id` et `platform` facultatifs. Les liens éventuels doivent appartenir à la matière ciblée.
- `POST /api/v1/teachers/classes/{classId}/subjects/{subjectId}/assessments` crée et annonce un contrôle (`title`, `scheduled_at`, `summary`, `material`, `topics`). Chaque sujet peut référencer un chapitre de la même matière.
- `POST /api/v1/teachers/classes/{classId}/announcements` crée une annonce de classe (`kind`, `title`, `body`, `urgent`, `updates_notebook`, `starts_at`, `target_students`, `target_parents`, `duration_hours`). Les types de l'écran Note de classe sont `late`, `room_change`, `homework` et `general`. Les destinataires sont enregistrés séparément dans `news_targets.role`; au moins un rôle doit être sélectionné. Les valeurs omises gardent la compatibilité des anciens clients : élèves uniquement et 24 heures. Les durées acceptées sont 24, 48, 168 ou 336 heures; par défaut, l'expiration est calculée à partir de `starts_at` ou de l'heure courante. Le professeur doit gérer la classe ou l'une de ses matières. Pour une annonce destinée aux élèves, l'API diffuse après enregistrement l'événement Realtime `class_announcement_published` sur `class:{classId}:announcements`; les élèves au premier plan actualisent leur agenda et le badge d'alertes sans attendre le rafraîchissement périodique.
- Le ciblage `parent` est persisté, mais cette API ne fournit pas encore de route de lecture d'agenda parent; la prise en charge côté parent nécessite cette intégration.
- `GET /api/v1/teachers/classes/{classId}/documents` renvoie les identifiants des documents du Sac associés à cette classe par le professeur connecté. `PUT` sur la même route remplace la sélection avec `{"document_ids":["<uuid>"]}`; une liste vide détache tout. Les documents doivent appartenir au professeur, la liste est limitée à 200 éléments et la mise à jour est transactionnelle.
- `GET /api/v1/teachers/classes/{classId}/documents/sharing-settings` lit les préférences de partage du professeur pour la classe (`subject_id`, `message`, `target_students`, `target_student_ids`, `target_parents`, `duration_hours`). `PUT` enregistre les mêmes champs et répond `204`; `message` et `target_student_ids` restent facultatifs pour les anciens clients. Une liste d'identifiants cible les élèves actifs sélectionnés et est validée contre la classe; une liste vide avec `target_students: true` conserve le comportement historique « tous les élèves ». La matière peut être `null`; au moins un destinataire est requis. `duration_hours` accepte 24, 48, 168, 336 ou `null` pour une durée indéterminée (sans expiration). Les élèves éligibles accèdent désormais aux documents via les routes de lecture dédiées; cette intégration ne publie pas encore les documents aux parents.
- `PUT /api/v1/teachers/classes/{classId}/subjects/{subjectId}/documents` associe à une matière les documents déjà liés à la classe ou créés pour celle-ci (`{"document_ids":["<uuid>"]}`). Les documents absents de la liste restent associés à la classe sans matière; les documents ainsi associés sont visibles sous la matière si les préférences de partage aux élèves sont actives.
- `POST /api/v1/teachers/classes/{classId}/documents/files` reçoit le fichier ajouté lors de la création de classe et l'associe à cette classe. Son objet est stocké dans le bucket privé `emplois_du_temps` (configurable via `SUPABASE_CLASS_FILES_BUCKET`). Le document reste visible dans le Sac du professeur; les fichiers ajoutés depuis « Mon sac » continuent d'utiliser `sac`.
- Les trois routes de création exigent une session professeur et l'accès à la classe/matière concernée. Les identifiants externes et les objets liés sont vérifiés côté serveur.

## Sac du professeur

- `GET /api/v1/teachers/sac` exige la session et le rôle `teacher`. Il renvoie `{"documents":[...],"playlists":[...]}`. Chaque document porte `id`, `title`, `kind` (`cours` ou `exercice`), `content`, `summary`, `class_name`, `file_name`, `mime_type`, `size_bytes`, `synced` et `created_at`.
- `POST /api/v1/teachers/sac/documents` attend du `multipart/form-data` : `title` et `kind` obligatoires, puis `class_id`, `content`, `summary` et `file` facultatifs. Une note sans fichier est valide.
- Le fichier est envoyé dans le bucket **privé** `sac` (Supabase Storage). Rien n'est public : le client doit demander `GET /teachers/sac/documents/{documentId}/link`, qui renvoie `{"url":"...","expires_at":"..."}` avec un lien signé de `SUPABASE_SIGNED_URL_TTL` (une heure par défaut). L'URL renvoyée est complète (`{SUPABASE_URL}/storage/v1/object/sign/...`) et s'ouvre sans en-tête `Authorization`. Le backend mémorise le bucket de chaque fichier afin que les liens et suppressions utilisent le bon bucket.
- Taille maximale d'un fichier : `SUPABASE_MAX_UPLOAD_BYTES` (20 Mo par défaut). Un fichier trop gros ou sans nom renvoie `400 file_rejected`.
- Formats acceptés par le bucket privé : PDF, JPEG, PNG, WEBP, Word (`.doc`, `.docx`), Excel (`.xls`, `.xlsx`), PowerPoint (`.ppt`, `.pptx`), TXT et CSV. Un autre format renvoie `415 unsupported_file_type` : c'est le bucket qui refuse le type MIME, pas une panne serveur. Le client applique le même contrôle avant l'envoi pour éviter un transfert inutile.
- La liste des types MIME du bucket est portée par `cmd/storage-bucket` ; relancer `go run ./cmd/storage-bucket` après une modification aligne un bucket déjà existant (taille maximale et types autorisés) sans toucher aux fichiers stockés.
- Si `SUPABASE_URL` ou `SUPABASE_SERVICE_ROLE_KEY` est absent, l'API démarre quand même : la lecture, les notes texte, les playlists et la suppression fonctionnent, tandis que l'envoi d'un fichier et les liens répondent `503 storage_unavailable`.
- `PATCH /teachers/sac/documents/{documentId}` met à jour `content` et `summary` (résumé IA gardé en base). `DELETE` retire le document **et** supprime son fichier du bucket.
- `POST /teachers/sac/sync` horodate les documents jamais synchronisés et renvoie `{"synced": n}`. Les fichiers étant envoyés à la création, cette route sert aux notes texte et aux imports antérieurs.
- Playlists : `POST /teachers/sac/playlists {name}`, `PUT /teachers/sac/playlists/{id} {name?, document_ids?}` pour renommer et remplacer la sélection, `DELETE /teachers/sac/playlists/{id}`. Un nom déjà utilisé renvoie `409 playlist_exists`; une playlist ou un document d'un autre professeur renvoie `404`.

## Sources de cours (OCR Mistral)

L'écran « Source du cours » importe un PDF ou une image. Le backend vérifie le fichier, le conserve dans le bucket privé, l'envoie à **Mistral OCR** et renvoie le texte page par page. L'IA pédagogique n'intervient pas ici : seule l'extraction documentaire est réalisée.

- `POST /api/v1/teachers/course-sources` attend du `multipart/form-data` : `file` obligatoire, puis `file_name` et `course_id` facultatifs. Réponse `201` avec `id`, `source_type` (`pdf` ou `image`), `status`, `file_name`, `mime_type`, `size_bytes`, `page_count`, `text`, `pages`, `model`, `validated` et `created_at`.
- Chaque page porte `index`, `text` (Markdown), et, lorsque le fournisseur les renvoie, `tables`, `images` (avec `stored`) et `blocks`. Les pages sont triées par `index` croissant.
- Formats acceptés : `application/pdf`, `image/png`, `image/jpeg`, `image/webp`. Le format réel est vérifié à partir des octets ; une extension incohérente renvoie `415 unsupported_media_type`.
- Limites : `MISTRAL_OCR_MAX_PDF_BYTES` (20 Mo par défaut) et `MISTRAL_OCR_MAX_IMAGE_BYTES` (10 Mo). Un fichier trop gros renvoie `413 file_too_large`.
- Le document original est conservé. `GET /teachers/course-sources/{sourceId}/file` renvoie `{"url":"...","expires_at":"..."}` avec un lien signé de `SUPABASE_SIGNED_URL_TTL`. Les images extraites sont conservées dans le bucket si `MISTRAL_OCR_INCLUDE_IMAGES=true`.
- `GET /teachers/course-sources?course_id=` liste les sources du professeur. `GET /teachers/course-sources/{sourceId}` lit une source ; une source d'un autre professeur renvoie `404 source_not_found`.
- `PATCH /teachers/course-sources/{sourceId}` accepte `text`, `pages` (`[{index, text}]`), `validated` et `course_id`. Une page inconnue renvoie `400 invalid_request`. Lorsque `pages` est fourni sans `text`, le texte complet est recalculé à partir des pages. `course_id: ""` détache la source de son cours.
- `POST /teachers/course-sources/{sourceId}/extract` relance l'OCR sur le fichier déjà stocké (`200`). `DELETE /teachers/course-sources/{sourceId}` supprime la source, son fichier original et ses images extraites (`204`).
- `POST` et `PUT /teachers/courses` acceptent `source_ids` (20 maximum). Le rattachement remplace la liste précédente et n'accepte que des sources **validées** ; une source invalide ou appartenant à un autre professeur renvoie `400 invalid_request`. `GET /teachers/courses` renvoie `source_ids` pour chaque cours.
- Erreurs du fournisseur : `502 ocr_authentication_failed`, `429 ocr_rate_limited`, `422 document_unreadable`, `422 ocr_response_invalid`, `503 ocr_unavailable`, `504 ocr_timeout`. Sans `MISTRAL_API_KEY`, l'API démarre et ces routes répondent `503 ocr_unavailable`. Sans stockage, elles répondent `503 storage_unavailable`.
- L'extraction est synchrone et bornée par `MISTRAL_OCR_TIMEOUT` (45 s par défaut). `HTTP_REQUEST_TIMEOUT` et `HTTP_WRITE_TIMEOUT` doivent rester supérieurs. Détails : `documentation/MISTRAL_OCR.md`.

## Rattachement d'un élève à une classe

Le code de classe fait **8 caractères** (`XXXX-XXXX`), comme celui généré à la création de la classe. Seul son empreinte SHA-256 est stockée : le code n'est affiché qu'une fois au professeur.

`POST /api/v1/accounts` crée une session élève valable 7 jours. Il renvoie aussi, lorsque la migration `00018` est appliquée, un **jeton de rattachement** (`join_token`) valable 15 minutes et à usage unique, réservé au rattachement immédiat. Ce jeton ne remplace pas la session et n'ouvre aucune autre route.

- `POST /api/v1/accounts` renvoie `access_token`, `token_type` et `expires_at`; elle renvoie aussi `join_token` et `join_token_expires_at` si la migration `00018` est appliquée. En son absence, la session est créée, mais le rattachement immédiat par jeton est indisponible.
- `POST /api/v1/classes/join` avec `Authorization: Bearer <access_token>` et `{"code":"AB3D-7K9M"}` crée une demande d'accès pour une session élève déjà authentifiée sans créer de seconde session; la réponse `201` contient `status: "pending"` sans données de classe.
- Le flux immédiat reste possible avec `Authorization: Bearer <join_token>`. Dans ce cas, la réponse `201` contient aussi `access_token`, `token_type: "Bearer"` et `expires_at` : une session élève est créée avec le rattachement. Le code de classe n'est jamais renvoyé.
- Toute nouvelle adhésion reste **en attente d'approbation** (`pending`) : aucune donnée de la classe n'est renvoyée à l'élève (nom, école, matières, chapitres, cours ou emploi du temps). Son cahier ne contient que son profil et `access: "awaiting_teacher"`. Le professeur qui gère la classe peut consulter les demandes avec `GET /api/v1/teachers/classes/{classId}/join-requests`, puis approuver avec `POST /api/v1/teachers/classes/{classId}/join-requests/{studentId}/decision` et `{"status":"active"}`, ou refuser avec `{"status":"refused"}`. Une adhésion déjà active reste active ; une demande refusée peut être soumise à nouveau avec le code de classe.
- Les contrôles restent bloquants : code inconnu, code expiré, classe fermée ou classe pleine empêchent la demande. L'effectif n'inclut que les élèves approuvés; l'approbation renvoie `409 class_full` si la capacité est atteinte entre-temps.
- Le jeton n'est consommé **qu'en cas de succès** : un code erroné laisse le jeton utilisable pour réessayer pendant sa validité.
- Erreurs : `401 join_token_invalid`, `422 class_code_invalid`, `410 class_code_expired`, `409 class_closed`, `409 class_full`.

## Matières d'une classe

Une classe = un code. Les matières s'y ajoutent, chacune avec son professeur : l'élève saisit le code **une seule fois** et voit toutes les matières.

- `POST /api/v1/teachers/classes/{classId}/subjects` avec `{"subject":"Français"}` ajoute une matière. Réponse `201` : `id` (classe), `name`, `level`, `school_name`, `subject_name`, `join_code`. La classe garde son code.
  - `400 invalid_request` : nom vide, inférieur à 2 ou supérieur à 100 caractères.
  - `403 class_not_assigned` : le professeur n'est ni titulaire ni enseignant de cette classe.
  - `404 class_not_found`.
  - `409 subject_exists` : la matière est déjà dans la classe.
- `POST /api/v1/teachers/classes/join` avec `{"code":"AB3D-7K9M","subject":"Français"}` rattache un **second professeur** à une classe existante.
  - La classe doit être dans un établissement du professeur, sinon `403 class_outside_school`.
  - `404 class_code_unknown` : code inconnu, expiré ou classe fermée.
  - `409 subject_exists` : le professeur enseigne déjà cette matière dans cette classe.
  - Si la classe a été créée avant le stockage du code en clair (`join_code` nul), un nouveau code est généré et renvoyé : le professeur reçoit donc toujours un code partageable. L'ancien code cesse alors de fonctionner.
- Le nom de matière est un texte libre, sans référentiel : « Maths » et « Mathématiques » resteraient deux matières distinctes.

## Détail d'une classe

- `GET /api/v1/teachers/classes/{classId}` exige la session et le rôle `teacher`. Il renvoie le détail réellement enregistré : `id`, `name`, `level`, `school_name`, `student_count`, `male_count`, `female_count`, `join_code`, `subject`, `room`, `schedule`, `chapter`, `next_lesson`, `subjects` et `lessons`. Chaque matière porte `id`, `name`, `teacher` (chaîne vide si aucun enseignant n'est affecté), `note` (note partagée, vide si aucune), `chapters` (`id`, `title`, `first_page`, `last_page`, `page`, `note`, `completed_subtitles_on`, `attachments`) et `slots` (`day`, `time`, `room`). `completed_subtitles_on` est un objet associant chaque sous-titre terminé à sa date ISO (`YYYY-MM-DD`). Chaque pièce jointe contient `id`, `title` et `kind` (`cours` ou `exercice`).
- `PUT /api/v1/teachers/classes/{classId}/subjects/{subjectId}/note` avec `{"content":"..."}` enregistre la note partagée avec les élèves actifs de la classe. Une chaîne vide efface la note. Seul un professeur qui gère la classe ou enseigne cette matière peut l'enregistrer; le contenu est limité à 4 000 caractères.
- `PUT /api/v1/teachers/classes/{classId}/subjects/{subjectId}/syllabus` remplace atomiquement les créneaux hebdomadaires, le syllabus et les ressources attachées aux chapitres. Exemple : `{"slots":[{"day":"monday","time":"8h – 10h","room":"B12"}],"chapters":[{"title":"Fonctions affines","page":"p. 108 – 130","note":"","weekday":"wednesday","scheduled_on":"2026-11-25","subtitles":["Définition"],"completed_subtitles":["Définition"],"completed_subtitles_on":{"Définition":"2026-11-25"},"document_ids":["uuid-du-document"]}]}`. Réponse `204`. Le jour et la date d'un chapitre peuvent être renseignés même sans créneau hebdomadaire correspondant. Les `completed_subtitles_on` doivent associer un sous-titre terminé à une date ISO (`YYYY-MM-DD`). Les `document_ids` doivent référencer des documents du sac appartenant au professeur. Les jours acceptés sont `monday` à `sunday`; les tableaux vides suppriment la configuration correspondante.
  - `400 invalid_request` : jour inconnu ou en double, page ou identifiant de document invalide/inaccessible, ou limite de champs dépassée.
  - `403 teacher_role_required`, `404 subject_not_found`, `415 unsupported_media_type`.
- Les `slots` renvoyés par le détail sont les créneaux récurrents sauvegardés. Pour les anciennes matières sans emploi du temps configuré, les créneaux continuent d'être déduits des séances réellement planifiées.
- `room`, `schedule`, `chapter` et `next_lesson` sont dérivés de la **prochaine séance dont la fin n'est pas passée**, calculée dans le fuseau `Africa/Brazzaville`. Ils valent `null` s'il n'y a aucune séance à venir : aucune valeur n'est inventée.
- `join_code` est le code de rattachement en clair, réaffichable au professeur propriétaire. Il vaut `null` pour une classe créée avant l'ajout du stockage en clair : il faut alors le régénérer.
- `POST /api/v1/teachers/classes/{classId}/join-code` régénère le code et renvoie `{"join_code":"ZX9Y-4PLM","expires_at":"..."}`. L'ancien code cesse immédiatement de fonctionner. Une classe d'un autre professeur renvoie `404 class_not_found`.
- `GET /api/v1/teachers/classes/{classId}/students` liste les élèves **acceptés** de la classe (`status = active`), triés par nom : `id`, `first_name`, `last_name`, `gender` (`male`, `female` ou chaîne vide), `birth_date` (`null` si non renseignée) et `joined_at` (date d'acceptation, ou de demande à défaut). Une classe d'un autre professeur renvoie `404 class_not_found`.
- `subject` reprend le nom de la première matière, ou une chaîne vide s'il n'y en a aucune.
- Une classe d'un autre professeur renvoie `404 class_not_found`, comme une classe inexistante : la réponse ne révèle pas son existence. Un identifiant mal formé renvoie également `404`.
- `GET /api/v1/teachers/dashboard` reste la liste légère (nom, établissement, effectifs) : il n'est pas modifié.

## Connexion

Il n'y a pas de mot de passe : on se connecte avec un code à 6 chiffres envoyé au numéro ou au mail du compte.

### Professeur : code remis par l'administrateur

Un professeur **ne reçoit pas de SMS**. L'administrateur lui remet un code à 8 caractères, comme le code d'inscription, et le professeur l'entre dans l'app.

- Génération, côté serveur : `go run ./cmd/teacher-login-code -contact 057084427` (ou `-user-id <UUID>`). `DATABASE_URL` est lu dans l'environnement, ou dans `.env`. Le code est permanent et réutilisable jusqu'à sa prochaine régénération.
- Le code est stocké sous forme d'empreinte SHA-256 (`teacher_login_codes`) et **n'est affiché qu'une fois**, dans la console de l'administrateur.
- `POST /api/v1/sessions/teacher` avec `{"contact":"prof@example.test","code":"EW9S-N2CD"}`. Le contact (mail ou téléphone) doit correspondre au compte associé au code. Réponse `201` identique à `POST /sessions` : jeton de 7 jours, profil du professeur et son établissement.
- Le code permanent est réutilisable : chaque connexion valide ouvre une nouvelle session Bearer. La régénération remplace l'ancien code du professeur.
- Un compte sans rôle `teacher` est refusé par `403 teacher_role_required`.
- Limite : 10 tentatives par adresse cliente sur 15 minutes.

### Élève et parent : code par SMS

- `POST /api/v1/auth/otp/send` avec `{"phone":"+242060000004"}`. Réponse `202` avec `expires_in:300`. La réponse reste identique pour un compte inconnu afin de ne pas révéler son existence. `POST /api/v1/sessions/code` reste disponible avec l'ancien champ `contact`.
- `POST /api/v1/auth/otp/verify` avec `{"phone":"+242060000004","code":"123456"}`. Réponse `201` : session existante `Bearer` de 7 jours et profil utilisateur. `POST /api/v1/sessions` reste disponible avec le champ `contact`.
- Le code est numérique, à 6 chiffres, valable 5 minutes, stocké uniquement sous forme HMAC-SHA-256 avec une clé serveur distincte et consommé une fois. Au plus 5 vérifications sont possibles.
- Les demandes sont limitées par numéro (une par minute, cinq par heure) et par adresse cliente. Erreurs : `400 invalid_request`, `401 invalid_code`, `410 code_expired`, `429 too_many_attempts` ou `otp_rate_limited`, `503 login_code_unavailable`.
- eSMS Africa transporte le SMS. `delivery_status: not_confirmed` indique qu'aucun accusé de livraison réseau n'est disponible ; une acceptation fournisseur ne signifie pas que le SMS est livré. Les codes et numéros ne sont pas écrits dans les journaux. Les adresses e-mail ne sont pas prises en charge pour cette livraison SMS.
- `GET /api/v1/sms/health` indique la configuration locale du fournisseur (`configured` ou `unavailable`) sans exposer de clé et sans vérifier la livraison réseau.
- Configuration Sandbox, tests et restrictions Congo : voir [eSMS Africa](ESMS_AFRICA.md).

## Administration des codes professeurs

Routes montées **uniquement** lorsque `APP_ENV=development` : elles n'ont aucune authentification et permettent d'émettre des codes. En production, continuer à utiliser `go run ./cmd/teacher-code` et `go run ./cmd/teacher-login-code`.

- `GET /admin` sert la page HTML d'administration (aucune dépendance externe). Elle liste les établissements et les professeurs, puis permet de générer les deux types de codes et de les copier.
- `GET /api/v1/admin/schools` renvoie `{"schools":[{"id","name"}]}` pour alimenter la liste des établissements.
- `GET /api/v1/admin/teachers` renvoie `{"teachers":[{"id","first_name","last_name","phone","email","created_at"}]}` : comptes ayant le rôle `teacher`, triés par nom.
- `POST /api/v1/admin/teacher-codes` avec `{"school_id":"<UUID>","valid_for_days":90}` crée un code d'inscription pour l'établissement. `valid_for_days` est facultatif (90 par défaut, 1 à 365). Réponse `201 {"code","expires_at","school":{"id","name"}}`.
- `POST /api/v1/admin/teacher-login-codes` avec `{"contact":"+242…"}` ou `{"user_id":"<UUID>"}` crée ou remplace le code permanent de reconnexion d'un professeur existant. Le contact accepte un numéro à 9 chiffres, un numéro `242…` ou un e-mail. Le code est réutilisable sans expiration jusqu'à sa prochaine régénération. Réponse `201 {"code","teacher":{"id","first_name","last_name","phone","email"}}`.
- Le code en clair n'est renvoyé qu'une fois ; seule son empreinte SHA-256 est stockée. Erreurs : `400 invalid_request`, `404 school_not_found`, `404 teacher_not_found`, `422 teacher_role_required`, `500 admin_unavailable`.

## Conventions à suivre pour les futures routes

- JSON UTF-8; dates ISO 8601 et identifiants opaques.
- Validation et limites côté serveur; pagination par curseur opaque.
- Erreurs structurées avec code stable, sans stacktrace ni détail interne.
- Délai d'exécution par requête et arrêt gracieux du serveur.
- Les handlers HTTP appellent des cas d'utilisation, jamais SQL directement.
- Aucun mot de passe n'est stocké nulle part : élève et parent reçoivent un code OTP SMS géré côté backend, le professeur reçoit son code de l'administrateur.

## CORS

- En `APP_ENV=development`, les origines HTTP locales `localhost`, `127.0.0.1` et `[::1]` sont autorisées sur tout port pour le développement Flutter Web.
- Dans les autres environnements, configure `CORS_ALLOWED_ORIGINS` comme liste séparée par des virgules d'origines exactes, par exemple `https://app.example.com`. Les origines locales ne sont alors pas autorisées implicitement.
- Seules les méthodes `GET`, `POST`, `PUT` et `OPTIONS` et les en-têtes `Accept`, `Authorization` et `Content-Type` sont autorisés pour les pré-vols. Les cookies/credentials CORS ne sont pas activés.
