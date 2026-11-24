# Domaine

Le package définit `UserID`, les quatre rôles existants, les projections de `User`, `Preferences` et `Session`, ainsi que les erreurs métier stables. `Session.IsActiveAt` n'applique que les faits du schéma : non révoquée et expiration strictement future à l'instant fourni.

Il ne contient aucun mot de passe, OTP, jeton brut, hachage de jeton, code métier, détail PostgreSQL ou règle de durée de session. `public_link_code_hash` n'est pas exposé dans le modèle de lecture du profil.
