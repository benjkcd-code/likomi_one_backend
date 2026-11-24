# Application

`profile.go` contient le cas de consultation d'un profil : validation des identifiants, autorisation obligatoire avant lecture et projection vers un DTO sans données de session ou secrets. L'identifiant de l'acteur doit venir du principal authentifié par un futur middleware, jamais de la requête cliente. `ports.go` définit les frontières de lecture du profil, d'autorisation, de référence à un fichier de profil, de rôles, de préférences, de sessions et d'accès parent-enfant.

Les ports de mutation ne sont pas encore des cas d'utilisation. La création de compte, l'attribution de rôle, la mise à jour des préférences, l'émission/révocation de session et la règle de consentement parent-enfant attendent les décisions métier correspondantes.
