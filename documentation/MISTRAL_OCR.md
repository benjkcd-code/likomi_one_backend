# Extraction OCR Mistral

L'import d'un PDF ou d'une image dans l'écran « Source du cours » extrait le texte du document avec l'API OCR officielle de Mistral. L'extraction est une étape documentaire : elle ne construit pas le cours. Les contenus validés seront transmis plus tard au moteur pédagogique, qui devra s'appuyer sur eux sans inventer d'informations présentées comme provenant du document.

## Où se trouve le code

```text
internal/modules/identite/
  application/course_sources.go            Cas d'utilisation, validation, ports
  infrastructure/mistral/ocr.go            Adaptateur POST /v1/ocr
  infrastructure/postgres/course_sources.go Persistance
  transport/http/course_sources.go         Routes, multipart, erreurs HTTP
bd/migrations/00017_course_sources.sql     Migration Goose
bd/requetes/identite/course_sources.sql    Requêtes sqlc
lib/pages/teacher/teacher_course_source_service.dart   Client Flutter
lib/pages/teacher/course_source_import_screen.dart     Écran d'import (4 états)
```

Le port `ExtracteurDocuments` est défini côté consommateur (`identite/application`) ; l'adaptateur Mistral l'implémente. Le module ne dépend d'aucun SDK externe : le client utilise `net/http`.

## Configuration

| Variable | Défaut | Rôle |
|---|---|---|
| `MISTRAL_API_KEY` | vide | Clé serveur. Vide ⇒ l'API démarre et les routes d'import répondent `503 ocr_unavailable`. |
| `MISTRAL_OCR_MODEL` | `mistral-ocr-latest` | Modèle transmis dans `model`. |
| `MISTRAL_OCR_BASE_URL` | `https://api.mistral.ai` | Base HTTP, utile pour un proxy interne. |
| `MISTRAL_OCR_TIMEOUT` | `45s` | Délai de l'appel fournisseur. Doit rester `< HTTP_REQUEST_TIMEOUT`. |
| `HTTP_REQUEST_TIMEOUT` | `55s` | Borne d'exécution d'un handler. Doit rester `< HTTP_WRITE_TIMEOUT`. |
| `HTTP_WRITE_TIMEOUT` | `60s` | Délai d'écriture du serveur HTTP. |
| `MISTRAL_OCR_MAX_PDF_BYTES` | `20971520` | Taille maximale d'un PDF (20 Mo). |
| `MISTRAL_OCR_MAX_IMAGE_BYTES` | `10485760` | Taille maximale d'une image (10 Mo). |
| `MISTRAL_OCR_INCLUDE_IMAGES` | `true` | Conserve dans le bucket les images extraites de chaque page. |
| `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_STORAGE_BUCKET` | — | Stockage privé du fichier original. |

La clé n'est jamais exposée : ni dans une réponse, ni dans un journal, ni dans Flutter, ni dans le dépôt. `MISTRAL_API_KEY` doit être injectée par l'environnement ou un gestionnaire de secrets.

## Contrat fournisseur

`POST {MISTRAL_OCR_BASE_URL}/v1/ocr`, en-tête `Authorization: Bearer <clé>`.

Requête émise :

```json
{
  "model": "mistral-ocr-latest",
  "document": { "type": "document_url", "document_url": "data:application/pdf;base64,..." },
  "table_format": "markdown",
  "include_blocks": true,
  "include_image_base64": true,
  "image_limit": 20
}
```

Pour une image, `document` devient `{"type":"image_url","image_url":"data:image/jpeg;base64,..."}`. Aucun paramètre non documenté n'est envoyé.

Réponse exploitée : `pages[].index`, `markdown`, `header`, `footer`, `tables[]`, `images[]`, `blocks[]`, ainsi que `model`. Les pages sont triées par `index` croissant ; l'ordre du document est donc préservé. Les images sont décodées depuis `image_base64` (chaîne nue ou URI de données) puis conservées sous `teachers/{user}/sources/{source}/pages/...`. Les blocs et les coordonnées sont conservés tels quels pour une analyse ultérieure.

## Persistance

La table `files` existante porte le nom d'origine, le type MIME, la taille et la clé de stockage. Une seule table est ajoutée :

| Colonne | Rôle |
|---|---|
| `owner_user_id` | Professeur propriétaire, filtré sur chaque requête. |
| `course_id` | Cours associé, `NULL` tant que la source n'est pas rattachée. |
| `file_id` | Fichier original dans `files`. |
| `source_type` | `pdf` ou `image`. |
| `status` | `processing`, `ready` ou `failed`. |
| `page_count`, `ocr_text` | Nombre de pages et texte complet éditable. |
| `ocr_pages` | JSONB ordonné : texte, en-têtes, tableaux, images, blocs. |
| `ocr_model`, `failure_code` | Modèle utilisé et code d'échec stable. |
| `validated_at`, `sort_order` | Validation et ordre dans le cours. |

`stored_documents` n'est pas détournée : son usage (dossier, matière) reste inchangé.

## Sécurité et fiabilité

- Format réel vérifié par les octets (`%PDF-` dans les 1024 premiers octets, PNG, JPEG, WEBP), puis extension cohérente. Le `Content-Type` client n'est jamais cru.
- `MaxBytesReader` + `ParseMultipartForm(8 MiB)` + lecture bornée en mémoire : aucun fichier temporaire sur disque.
- Accès filtré par propriétaire ; une source d'un autre professeur renvoie `404`.
- Suppression de la source : ligne, fichier original et préfixe d'images extraites.
- Journalisation technique uniquement (type, taille, pages, durée, identifiant) ; jamais le texte, le nom du fichier ni la clé.
- Erreurs fournisseur traduites, corps jamais relayé.
- Le worker n'est pas sollicité : aucune file durable n'existe. L'appel est synchrone et borné. Une évolution asynchrone devra introduire une file et une reprise idempotente.

## Tests

```powershell
# Backend
go test ./internal/modules/identite/... ./internal/application/...
go vet ./...
go build ./...

# Frontend
flutter analyze
flutter test test/pages/teacher_course_source_service_test.dart `
             test/pages/course_source_import_screen_test.dart `
             test/pages/teacher_course_service_test.dart
```

Les tests unitaires du fournisseur utilisent `httptest` : aucun appel réel à Mistral. Ils vérifient le JSON émis, l'encodage base64, le décodage des images et tableaux, le tri des pages, les statuts 401/400/413/422/429/500/504, les réponses invalides et le délai.

Couverture fonctionnelle : PDF valide, image valide, PDF corrompu, image invalide, format refusé, fichier trop volumineux, clé absente, erreur de connexion, réponse OCR invalide, document multipage et ordre, correction du texte, plusieurs sources rattachées à un cours, accès entre professeurs.

## Migration

```powershell
$env:DATABASE_URL = "postgres://likomi:likomi@localhost:5432/likomi_one?sslmode=disable"
goose -dir bd/migrations postgres $env:DATABASE_URL up
sqlc generate
```

`00017_course_sources.sql` ajoute la table et ses index ; le `Down` la retire. Ne jamais exécuter la migration sur une base de production sans sauvegarde ni fenêtre de maintenance.

## Limites connues

- L'extraction est synchrone : une coupure réseau pendant l'analyse peut laisser une source `ready` côté serveur alors que l'app a échoué ; un nouvel envoi crée une seconde source (pas d'idempotence en v1).
- La limite de pages (`500`) est vérifiée après la réponse du fournisseur : le coût de l'appel est engagé.
- Les PDF chiffrés et les images HEIC sont refusés (`422 document_unreadable` ou `415 unsupported_media_type`) ; l'app invite à recommencer avec un autre fichier.
- Les formules, schémas et illustrations ne sont pas garantis : leurs références et l'original sont conservés pour une analyse ultérieure.

## Dépannage

**« Mes cours » affiche « Impossible de charger tes cours » alors que l'authentification fonctionne.**

Vérifier d'abord si la migration de la table des sources a été appliquée :

```sql
SELECT to_regclass('public.course_sources'); -- NULL ⇒ migration absente
```

Tant que la table manque, PostgreSQL renvoie `42P01` (`undefined_table`). Le service `ListTeacherCourses` traite cette erreur précise comme « fonctionnalité non déployée » : la liste des cours et son enregistrement continuent de fonctionner, `source_ids` restant vide. Toute autre erreur reste fatale et renvoie `500 courses_unavailable`.

Conséquences à connaître :

- Les routes `/api/v1/teachers/course-sources*` échouent (`500`) tant que la table n'existe pas : c'est attendu.
- Enregistrer un cours avec un `source_ids` non vide échoue explicitement, puisqu'aucune source ne peut être rattachée.
- Le correctif masque le symptôme, pas la cause : appliquer `00017_course_sources.sql` sur l'environnement concerné reste obligatoire pour activer l'OCR.

Pour diagnostiquer sans exposer de secret :

```powershell
# Lecture seule : la table est-elle visible ?
SELECT to_regclass('public.course_sources');
# Journal de l'API : chercher « lecture des cours professeur indisponible »
```

Ne jamais exécuter la migration sur une base de production sans sauvegarde ni fenêtre de maintenance.

