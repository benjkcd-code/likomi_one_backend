# Adaptateur PostgreSQL

`repository.go` implémente les ports de lecture profil/utilisateur, rôles, préférences et sessions au moyen du code généré depuis `bd/requetes/identite/identite.sql`. Le dépôt reste dans le package d'infrastructure; le module n'expose que les interfaces applicatives.

Les requêtes retournent des projections limitées : la lecture interne d'utilisateur ne sélectionne ni `public_link_code_hash` ni son expiration, et les lectures de session ne sélectionnent jamais `token_hash`. La projection applicative publique exclut en plus téléphone, e-mail et date de naissance. La reconnaissance cryptographique du credential reste hors de cet adaptateur.

Une absence de ligne est convertie en erreur de domaine appropriée. Les autres erreurs PostgreSQL sont propagées avec leur contexte; les violations d'unicité de rôle et la FK utilisateur de rôle sont converties explicitement. Les opérations isolées sont atomiques en une seule instruction, donc n'ouvrent pas de transaction applicative.

Les tests unitaires vérifient les conversions et la propagation d'erreur sans serveur. `repository_integration_test.go` utilise uniquement `IDENTITE_TEST_DATABASE_URL`, exige une base `test` ou suffixée `_test`, crée un schéma temporaire au nom aléatoire et le supprime à la fin. Il ne consulte jamais `DATABASE_URL` et ne peut pas cibler une base dont le nom n'est pas réservé au test.
