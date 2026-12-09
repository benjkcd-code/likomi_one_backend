# Adaptateur PostgreSQL

Les lectures de statut et d'invitation utilisent les requêtes sqlc du module. La création/rotation verrouille la ligne élève; la décision verrouille la demande, contrôle le lien parent vérifié, inscrit l'état et son historique dans une transaction.
