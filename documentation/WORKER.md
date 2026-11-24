# Processus worker

Le worker est un processus séparé de l'API, compilé depuis `cmd/worker`. Il ne sert pas de routes HTTP et ne reprend pas la composition des handlers de l'API.

## Responsabilités

- charger la configuration et construire uniquement ses dépendances ;
- enregistrer explicitement les tâches réellement implémentées ;
- exécuter les handlers avec contexte, délais, arrêt contrôlé et propagation des erreurs ;
- appliquer idempotence, reprise et observabilité au niveau de chaque tâche avant activation en production.

`internal/plateforme/file_attente/` contient actuellement le contrat technique minimal d'un dépôt de tâches (`Reclamer`, `Terminer`, `Reprogrammer`). Il ne fournit pas de stockage durable ni de boucle de traitement. Aucune table, file externe, broker ou Redis n'est ajoutée par cette architecture.

Le worker actuel attend un signal d'arrêt et ne traite aucune tâche métier. Une tâche ne doit être enregistrée qu'après définition de son propriétaire, de son contrat d'entrée, de sa politique de retry/idempotence, de sa persistance et de ses tests.

## Cycle de vie cible

```text
cmd/worker
  ├─ configuration et journalisation
  ├─ adaptateurs partagés requis
  ├─ composition des modules et handlers de tâches
  ├─ démarrage de l'exécuteur
  ├─ signal/erreur -> arrêt des traitements en cours
  └─ fermeture des ressources
```

La connexion PostgreSQL ne doit pas faire l'objet d'un ping bloquant au démarrage. Une tâche nécessitant la base doit signaler explicitement une indisponibilité, tandis que le processus suit sa politique d'arrêt/reprise documentée.
