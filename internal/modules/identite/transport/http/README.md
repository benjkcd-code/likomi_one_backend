# Transport HTTP

`RequireSession` est un middleware composable pour les routes privées futures. Il accepte un seul en-tête `Authorization: Bearer <secret>`, délègue la validation au port applicatif, puis place le principal authentifié dans le contexte HTTP via `PrincipalFromContext`. Les handlers obtiennent l'identifiant de l'appelant depuis ce principal, jamais depuis le corps de la requête.

Les credentials absents, inconnus, expirés, révoqués ou associés à un compte supprimé reçoivent une réponse `401` générique. Une erreur de dépendance technique reçoit `503` générique. Le middleware ne journalise jamais le secret et ne retourne pas de détails internes. Les endpoints de santé restent publics; aucune route métier n'est encore enregistrée ni protégée.

Ne pas implémenter ici de connexion, première connexion, récupération d'accès, renouvellement, ni accès direct à PostgreSQL. La durée de session et le processus d'émission doivent être validés avant qu'une authentification complète soit déclarée opérationnelle.
