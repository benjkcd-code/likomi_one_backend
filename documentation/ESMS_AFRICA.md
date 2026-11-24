# eSMS Africa — OTP Likomi One

## Architecture

Likomi génère et vérifie ses propres codes OTP. Le code à 6 chiffres est produit avec `crypto/rand`, son empreinte HMAC-SHA-256 (avec une clé distincte) est enregistrée dans `login_codes`, et la validation crée une session via le mécanisme identité existant.

eSMS Africa est uniquement le transport SMS, derrière une interface fournisseur. L'adaptateur utilise l'API SMS classique documentée :

```text
POST https://sms.esmsafrica.io/api/messages/send
Authorization: Bearer <ESMS_TOKEN>
Content-Type: application/json
```

Le corps contient `to`, `text` et `sender_id`. La réponse `queued` ou `submitted` signifie que la demande a été acceptée par la plateforme ; elle ne confirme pas la livraison au téléphone.

L'API Verify eSMS est distincte : `POST /v1/verify/start` et `POST /v1/verify/check`. Elle est documentée et disponible en test, mais cette intégration ne l'utilise pas : les OTP sont gérés côté Likomi, conformément au stockage local de l'empreinte et à l'émission de session du backend.

## Clés et configuration

1. Créer un compte eSMS Africa, puis une clé dans **Developers → API Keys**, avec **Environment: Test**.
2. Vérifier que la clé commence par `esms_test_`. La clé reste côté backend ; ne jamais la placer dans Flutter, une réponse HTTP ou un journal.
3. Copier [.env.example](../.env.example) vers `.env` et renseigner les paramètres ci-dessous. `.env` est ignoré par Git.
4. Générer une clé HMAC aléatoire de 32 octets et la conserver comme secret serveur `OTP_HASH_SECRET` (64 caractères hexadécimaux). La garder stable entre les redémarrages et ne jamais la committer.

```dotenv
APP_ENV=development
ESMS_API_URL=https://sms.esmsafrica.io
ESMS_TOKEN=
ESMS_ENVIRONMENT=test
ESMS_SENDER_ID=eSMSAfrica
OTP_HASH_SECRET=
OTP_LENGTH=6
OTP_EXPIRATION=5m
OTP_MAX_ATTEMPTS=5
```

Avec `ESMS_TOKEN` renseigné, le démarrage exige une clé HMAC valide. En mode `test`, le backend refuse toute clé qui ne commence pas par `esms_test_`. Le mode `live` exige `APP_ENV=production` et une clé `esms_live_`.

## Lancement et vérifications

Depuis la racine du backend, après configuration de PostgreSQL :

```powershell
go run ./cmd/api
```

Vérifier la configuration locale du fournisseur :

```powershell
Invoke-RestMethod http://localhost:8080/api/v1/sms/health
```

La réponse indique `configured`, l'environnement et `delivery: not_checked`. Cette route ne contacte pas eSMS et ne promet pas que le fournisseur ou le réseau mobile est disponible.

Pour tester l'envoi au Sandbox, utiliser un numéro E.164 et la clé `esms_test_` :

```powershell
$body = @{ phone = "+242069611047" } | ConvertTo-Json
Invoke-RestMethod -Method Post `
  -Uri http://localhost:8080/api/v1/auth/otp/send `
  -ContentType "application/json" `
  -Body $body
```

Le statut `202` confirme que la demande a été acceptée par Likomi ; `delivery_status: not_confirmed` indique qu'aucun accusé de livraison réseau n'est disponible. Avec une clé de test, eSMS ne contacte aucun téléphone et ne débite aucun crédit. L'API SMS classique ne renvoie pas le code généré par Likomi ; le backend ne l'expose ni dans ses journaux ni dans sa réponse. Le parcours de vérification est donc couvert par les tests automatisés avec un fournisseur simulé, pas par la réception d'un SMS Sandbox.

Pour vérifier la connexion après un code saisi par l'utilisateur :

```powershell
$body = @{ phone = "+242069611047"; code = "123456" } | ConvertTo-Json
Invoke-RestMethod -Method Post `
  -Uri http://localhost:8080/api/v1/auth/otp/verify `
  -ContentType "application/json" `
  -Body $body
```

Un code réel reçu par SMS est requis pour ce test manuel. En cas de succès, la réponse contient la session existante `Bearer`. Les anciens chemins `/api/v1/sessions/code` et `/api/v1/sessions` restent disponibles.

Tests automatiques sans SMS réel :

```powershell
go test ./internal/modules/identite/application ./internal/modules/identite/transport/http ./internal/plateforme/configuration ./internal/plateforme/sms/...
go test ./...
```

Le test réel de l'API Sandbox est optionnel et demande un opt-in explicite. Il envoie uniquement un message simulé avec une clé `esms_test_` :

```powershell
$env:ESMS_RUN_SANDBOX_TEST = "true"
$env:ESMS_ENVIRONMENT = "test"
$env:ESMS_TOKEN = "<clé esms_test_>"
$env:ESMS_SANDBOX_PHONE = "+242069611047"
go test ./tests/integration -run TestESMSAfricaSandbox -v
```

Ne pas configurer une clé LIVE pour ce test.

## Congo-Brazzaville (+242)

La documentation eSMS répertorie le Congo (`CG`, `+242`), MTN et Airtel, avec prise en charge OTP. Elle recommande l'enregistrement du Sender ID. Le Sandbox accepte un Sender ID de test, mais `eSMSAfrica` n'est pas un expéditeur par défaut documenté comme disponible en LIVE au Congo. Avant toute mise en production, vérifier la disponibilité du pays sur le compte eSMS et demander l'approbation d'un Sender ID adapté. Cette intégration ne fait aucun achat, paiement ou demande d'enregistrement payante.

Les numéros locaux congolais à 9 chiffres sont normalisés vers `+242`; les numéros internationaux valides E.164 sont également acceptés. Aucun pays n'est deviné pour un numéro local étranger.

## Passage en LIVE

À effectuer seulement après approbation explicite du lancement et configuration côté exploitation :

1. Faire approuver un Sender ID pour le Congo et confirmer les routes MTN/Airtel.
2. Configurer `APP_ENV=production`, `ESMS_ENVIRONMENT=live`, une clé `esms_live_` et le même `OTP_HASH_SECRET` persistant.
3. Vérifier les restrictions Sender ID et l'état du pays dans le compte eSMS.
4. Effectuer un test payant uniquement après accord explicite et vérification du destinataire, du coût et du budget.

Une clé TEST ne peut pas être utilisée en LIVE ; toute combinaison incohérente est rejetée au chargement de la configuration et à l'envoi.

## Diagnostic

- `sms/health` retourne `503`: `ESMS_TOKEN` absent ; l'envoi OTP est indisponible.
- Démarrage refusé avec une clé: vérifier les préfixes `esms_test_` / `esms_live_`, `ESMS_ENVIRONMENT` et `APP_ENV`. Ne jamais copier la clé dans un ticket ou un journal.
- `401`: clé absente, invalide ou du mauvais environnement.
- `402 insufficient_balance`: réponse fournisseur ; aucun crédit n'est acheté automatiquement. Avec une clé TEST, aucun débit n'est attendu.
- `403 sender_id_required` ou `sender_not_approved`: approbation Sender ID requise en LIVE ; ne pas contourner par un expéditeur par défaut.
- Erreur réseau ou délai dépassé: la réponse ne prouve pas si le transport a accepté le SMS. Ne pas traiter cela comme une livraison ; vérifier les journaux eSMS avec les outils du compte sans enregistrer le code ou le token.
- `429 otp_rate_limited`: attendre la période de limitation (par numéro : une demande par minute et cinq par heure ; une limite HTTP additionnelle est appliquée par adresse IP).
- Les journaux du backend ne contiennent ni le code OTP, ni le numéro, ni la clé fournisseur.

## Références officielles

- [eSMS Africa API Reference](https://docs.esmsafrica.io/docs/api-reference)
- [Send SMS](https://docs.esmsafrica.io/docs/api-reference/sms/send)
- [eSMS Verify](https://docs.esmsafrica.io/docs/verify/verifications)
- [Sandbox / test keys](https://docs.esmsafrica.io/docs/sms/test-keys)
- [Congo et couverture africaine](https://docs.esmsafrica.io/docs/sms/countries)
- [Sender IDs](https://docs.esmsafrica.io/docs/sms/sender-ids)
