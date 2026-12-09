# Fondations du mode hors ligne

## État au 25 novembre 2026

La synchronisation générique des espaces Élève et Enseignant n'est pas
implémentée. Le protocole actuellement ajouté au backend ne concerne que les
rappels.

### Protocole existant

- `POST /api/v1/sync/push` exige une session Bearer et accepte de 1 à 100
  opérations JSON dans un corps limité à 128 Kio.
- Une opération contient `operation_id` (UUID), `client_id`, `operation`
  (`upsert` ou `delete`) et `base_version`. Un `upsert` transporte aussi
  `title`, `remind_at` et `done`.
- Le backend rattache les lignes à l'identifiant de l'utilisateur authentifié,
  jamais à un identifiant fourni par le client. Les reçus idempotents sont
  également séparés par utilisateur.
- Le reçu contient l'empreinte SHA-256 du contenu normalisé. Réutiliser un
  `operation_id` avec un contenu différent est rejeté avec HTTP 409 au lieu de
  faire acquitter au client une modification qui n'a pas été appliquée.
- La version de base est comparée à la version du rappel. En cas d'écart, le
  résultat est `conflict` et transporte l'état serveur lorsqu'il existe.
- Une mutation, son entrée dans `sync_changes`, l'avancement du curseur et le
  reçu de l'opération sont écrits dans une transaction PostgreSQL.
- `GET /api/v1/sync/pull?cursor=N&limit=100` ne renvoie que les changements du
  compte authentifié, en ordre de curseur. Le client n'enregistre le nouveau
  curseur qu'après traitement de la page. Les suppressions sont conservées en
  tombstones (`deleted_at`) et renvoyées dans le flux.
- La migration 00033 initialise le flux et les curseurs à partir des rappels
  déjà présents. Son exécution sur PostgreSQL n'a pas été vérifiée dans cette
  phase.

Le client Flutter possède une outbox persistante avec un UUID par opération,
un compte (`userScope`), une entité, le JSON utile, la version de base, la date,
un compteur de tentatives et la dernière erreur. Les enregistrements du rappel
et de son opération sont écrits dans une transaction Drift. La récupération
réapplique les changements par version; le traitement répété d'une page est
donc prévu pour être idempotent. Les invités ne sont pas envoyés au serveur.

## Stockage local et chiffrement à prévoir

Les rappels existants sont des données personnelles stockées dans SQLite sans
chiffrement au niveau de la base visible dans la configuration Drift actuelle.
Les protections de stockage du système d'exploitation ne remplacent pas le
chiffrement de la base, de ses journaux et de ses sauvegardes.

Avant d'enregistrer des données d'élèves ou d'enseignants, retenir un SQLite
chiffré compatible avec la version Drift verrouillée par l'application. La
documentation Drift actuelle présente SQLite3MultipleCiphers ainsi que des
options d'exécuteur chiffré; il faut confirmer la compatibilité native Android
et iOS, le mode de chiffrement, les versions minimales et le comportement des
builds de production avant de choisir une dépendance.

Générer une clé aléatoire propre à l'installation et la protéger avec le
stockage matériel/sécurisé de la plateforme (Android Keystore, iOS Keychain).
Ne pas stocker la clé dans SQLite, les préférences non protégées, les sources,
les journaux ou les sauvegardes. Éviter les clés dérivées d'un mot de passe
utilisateur réutilisé sur plusieurs appareils. Tester explicitement le
verrouillage de l'appareil, la restauration de sauvegarde, la réinstallation,
la perte de clé et la suppression lors de la déconnexion/changement de compte.

Une perte de clé rend les données chiffrées irrécupérables : le produit doit
choisir entre exclure la base des sauvegardes et accepter la perte locale, ou
concevoir une récupération de clé sécurisée. La migration depuis les bases
SQLite/Hive existantes doit chiffrer les données sans les supprimer avant
validation de la copie, et prévoir une reprise après interruption. L'effacement
cryptographique de la clé à la déconnexion peut protéger les données, mais
uniquement après que l'outbox du compte a été synchronisée ou que l'utilisateur
a explicitement accepté de perdre ses opérations en attente.

Références techniques à revalider au moment de l'intégration :

- [Drift — Database encryption](https://drift.simonbinder.eu/platforms/encryption/)
- [Android — Android Keystore system](https://developer.android.com/privacy-and-security/keystore)

## Procédure de vérification PostgreSQL

Ne pas lancer cette procédure contre une base de production. Provisionner une
base isolée dédiée aux tests, avec un nom et des identifiants réservés aux tests,
puis appliquer toutes les migrations jusqu'à 00033. Vérifier le schéma, les
contraintes, les index et les anciennes lignes de rappels. Exécuter ensuite les
tests d'intégration de push, de répétition d'opération, de conflit, de tombstone,
de pagination des curseurs et d'isolation entre deux utilisateurs. Toute
configuration de test doit refuser explicitement les hôtes et noms de base de
production; ne jamais afficher l'URL ou les secrets de connexion dans les logs.

À la date de ce rapport, aucun client PostgreSQL de test dédié n'a été identifié
dans l'environnement de développement. La migration n'a donc pas été appliquée.
