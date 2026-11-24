# Sécurité

Il n'y a pas d'authentification par mot de passe ni de réinitialisation de mot de passe. Le login téléphone utilise un OTP de six chiffres, à usage unique et valable cinq minutes, vérifié côté backend avant d'émettre la session existante. Le `POST /api/v1/accounts` crée toujours un compte élève et ouvre une session Bearer de sept jours ; cette création ne vérifie pas à elle seule la propriété de la coordonnée fournie et ne constitue pas une preuve d'identité. Le parcours ne vérifie pas non plus un éventuel consentement parental.

Les sessions persistantes et les codes métier (invitation par matière, inscription à un cours, présence) restent des domaines distincts. Un jeton de rattachement à une classe n'est pas une preuve de propriété du téléphone ou de l'e-mail.

Principes à appliquer à toute future fonctionnalité :

- autorisations côté serveur et moindre privilège;
- validation des entrées à la frontière HTTP;
- secrets d'exploitation injectés par l'environnement ou un gestionnaire de secrets, jamais committés;
- journaux sans corps, jetons, coordonnées personnelles ou valeurs de paramètres;
- stockage privé des fichiers et URL temporaires;
- chiffrement des secrets de connecteurs;
- limites de requêtes et protections contre les abus selon les parcours.

Les variables de `.env.example` sont des valeurs locales de développement uniquement.

## SMS et OTP

- `ESMS_TOKEN` reste exclusivement côté backend ; les clés sont validées par environnement (`esms_test_` ou `esms_live_`) et ne sont jamais journalisées ni renvoyées au client.
- `OTP_HASH_SECRET` est un secret aléatoire distinct, d'au moins 32 octets, utilisé pour HMAC-SHA-256. Seule l'empreinte est persistée dans `login_codes`.
- Les OTP sont comparés en temps constant, l'invalidation après succès et l'incrément des échecs sont atomiques. Les demandes sont limitées par numéro et par adresse cliente.
- Les journaux n'incluent ni code, ni numéro, ni contenu SMS. Les erreurs fournisseur sont expurgées et ne sont pas relayées.
- Une réponse `queued`/`submitted` de l'API fournisseur confirme une acceptation, pas une livraison.
- Le Sandbox `esms_test_` ne contacte pas de téléphone et ne débite pas de crédit. Le test d'intégration distant est explicitement opt-in et refuse les clés LIVE.

## Import OCR

L'import d'un PDF ou d'une image suit ces règles :

- `MISTRAL_API_KEY` reste exclusivement côté serveur. Elle n'est jamais renvoyée dans une réponse HTTP, écrite dans un journal, transmise à Flutter ou committée.
- Le type réel du fichier est déterminé par ses octets (en-tête `%PDF-`, PNG, JPEG, WEBP) et par une extension cohérente. Le `Content-Type` et le nom fournis par le client ne sont pas une preuve.
- Les limites `MISTRAL_OCR_MAX_PDF_BYTES` et `MISTRAL_OCR_MAX_IMAGE_BYTES` sont appliquées avant l'envoi au fournisseur, avec `MaxBytesReader` et une lecture bornée en mémoire. Aucun fichier temporaire n'est écrit sur disque.
- Le document original et, si `MISTRAL_OCR_INCLUDE_IMAGES=true`, les images extraites sont stockés dans le bucket privé, sous `teachers/{user}/sources/...`. L'accès se fait par URL signée de courte durée.
- Chaque lecture, modification ou suppression est filtrée par `owner_user_id`; une source d'un autre professeur renvoie `404`.
- Les journaux ne contiennent ni le texte extrait, ni le nom du fichier, ni la clé API : seulement l'identifiant de source, le type, la taille, le nombre de pages, la durée et le statut.
- Les erreurs du fournisseur sont traduites en codes stables. Son corps de réponse n'est jamais relayé au client ni journalisé.
