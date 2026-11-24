# Autorisation et contrôle des accès

## Audit au 12 novembre 2026

### État existant

- L'authentification Bearer valide la session persistée, son expiration et sa révocation, puis refuse les utilisateurs dont `deleted_at` est renseigné.
- Le principal de l'application contient l'identifiant utilisateur, l'identifiant de session et les rôles provenant de `user_roles`.
- Le middleware HTTP place le principal dans le contexte. Aucun endpoint métier n'est actuellement enregistré ou protégé.
- Le cas d'utilisation de profil exige un port d'autorisation et vérifie l'autorisation avant la lecture. Avant cette évolution, son identifiant demandeur était une chaîne arbitraire, sans lien de type avec le principal.
- Les contrats d'identité exposent une vérification d'accès parent-enfant, mais aucune politique métier concrète de relation et de consentement n'est décidée.
- Les autres modules sont des packages de délimitation sans cas d'utilisation ni routes réelles; les contrôles d'accès aux ressources correspondantes n'existent donc pas encore.
- La documentation d'architecture interdit déjà les politiques globales implicites et garde l'autorisation au niveau du module propriétaire.

### Risques et lacunes

1. Aucun handler métier n'est actuellement présent; il n'existe pas encore de surface métier réelle sur laquelle appliquer ou tester les autorisations de bout en bout.
2. Des chaînes `actorID` passées directement aux cas d'utilisation pouvaient être confondues avec une identité authentifiée.
3. Les rôles ne définissent pas de permissions : aucune matrice validée n'indique quels rôles peuvent lire ou modifier quelles ressources.
4. Les politiques d'accès enseignant/classe, parent/enfant/consentement, fichiers/propriétaire/contexte, établissement et contenu pédagogique restent à définir.
5. Les contrats d'accès doivent rester fail-closed et être appelés avant toute lecture ou écriture sensible.

## Architecture retenue

```text
HTTP Authorization Bearer
        |
        v
identite.transport/http -- session validée --> Principal (user, session, rôles)
        |
        v
handler --> cas d'utilisation du module propriétaire
                    |
                    +--> internal/commun/autorisation : Request + Policy (contrat/outils)
                    |
                    +--> politique propre au module + ports de données du même module
```

Le principal est le seul sujet de sécurité; un identifiant client peut désigner la ressource cible, mais jamais remplacer l'identité du demandeur. Le middleware d'authentification reste distinct des politiques d'autorisation.

`internal/commun/autorisation` fournit un contrat technique `Policy` et une requête explicite composée d'un sujet authentifié, d'une action, d'une ressource et du contexte de l'opération. `Check` échoue en refus en l'absence de politique, valide les champs indispensables, transmet le contexte et distingue un refus (`ErrDenied`) d'une erreur opérationnelle. Il copie les tranches et map reçues pour éviter qu'une politique ne modifie les données de l'appelant. Ce package ne contient ni catalogue d'actions, ni règles, ni attribution automatique à partir d'un rôle.

Chaque module construit ses propres requêtes d'autorisation et implémente ses politiques. Le module propriétaire contrôle les ressources, impose les règles métier et effectue l'autorisation avant l'accès aux données. Les modules consommateurs n'accèdent pas à ses repositories.

## Règles concrètement appliquées

- Le cas d'utilisation profil prend un `Principal`, pas un `actorID` fourni séparément, et refuse un principal invalide.
- L'adaptateur d'autorisation du profil reçoit le principal complet et l'identifiant de la cible. Le cas d'utilisation exécute ce contrôle avant `ReadProfile`.
- Les contrats d'accès parent-enfant reçoivent le principal authentifié complet; aucun `parent_user_id` client ne peut définir le demandeur.
- La révocation de session reste limitée au propriétaire identifié par le principal et à la paire `(session_id, user_id)` contrôlée par le repository.
- Une session révoquée ou expirée, un utilisateur supprimé logiquement ou un principal invalide ne permet pas de franchir le middleware.
- Une politique absente échoue par refus; une erreur technique reste distincte et ne devient pas un succès.

Ces règles techniques ne signifient pas que tout parent a accès à tout enfant, ni qu'un rôle permet l'accès à toutes les ressources. Aucun droit métier n'est accordé par défaut.

## Contrats publics

- `identite.application.Principal` : identité, session et rôles validés; `IsAuthenticated` contrôle la cohérence structurelle.
- `identite.transport/http.PrincipalFromContext` : extraction du principal depuis le contexte authentifié.
- `commun/autorisation.Policy` : interface d'évaluation implémentée par le module propriétaire.
- `commun/autorisation.Request` : sujet, action, ressource et contexte typés par le contrat technique.
- `identite.ChildAccessAuthorizer` : vérification parent-enfant déléguée, avec principal, sans exposition de repository.
- `identite.application.ProfileAccessAuthorizer` : politique propre à l'accès aux profils.

## Décisions métier ouvertes

Aucune règle suivante n'est codée comme politique par défaut :

- matrice des permissions par rôle et par action;
- conditions pour qu'un parent consulte un enfant (lien actif, consentement, responsabilité légale, portée temporelle);
- accès enseignant aux établissements, classes, élèves et contenus;
- accès des élèves et utilisateurs `solo` aux cours et évaluations;
- accès aux fichiers selon propriétaire, rattachement à une ressource et partage;
- délégation, administration et attribution des rôles;
- visibilité des données après suppression logique et révocation transactionnelle de toutes les sessions.

Les processus métier qui possèdent ces données doivent proposer les politiques correspondantes et leurs tests avant l'exposition d'endpoints.

## Tests

Les tests unitaires couvrent la propagation du sujet/rôles/action/ressource/contexte, le refus par défaut sans politique, la distinction refus/erreur technique, l'immutabilité des entrées, la protection de l'identité appelante, le refus d'une politique de module avant lecture, l'absence de principal, l'authentification de session expirée/révoquée/invalide et le refus des utilisateurs supprimés. Les tests utilisent des doubles en mémoire; ils ne nécessitent aucune base PostgreSQL.

Le test PostgreSQL opt-in du repository identité est distinct et exige `IDENTITE_TEST_DATABASE_URL` visant une base nommée `test` ou suffixée `_test`. Il ne doit jamais être dirigé vers une base de production.

## Recommandation Mission 5

Choisir un premier cas d'usage métier réel et documenter avant son endpoint : acteur, cible, action, état de ressource requis, relations/consentements, rôles admissibles, erreurs publiques et tests négatifs. Faire implémenter la politique par le module propriétaire; n'ajouter au contrat commun que les champs nécessaires à ce cas d'usage.
