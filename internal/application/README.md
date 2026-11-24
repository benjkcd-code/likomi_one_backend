# Composition des applications

La composition des dépendances est actuellement explicite dans `cmd/api` et `cmd/worker`. Extraire un constructeur ici lorsque plusieurs composants réels devront être partagés, sans créer de conteneur d'injection prématuré.
