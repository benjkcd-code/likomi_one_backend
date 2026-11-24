package configuration

import (
	"bufio"
	"errors"
	"os"
	"strings"
)

// LireFichierEnv lit un fichier KEY=VALUE simple, pour les outils de
// développement et d'administration.
//
// Les lignes vides et les commentaires (#) sont ignorés, les espaces autour de
// « = » et les guillemets droits ou doubles sont retirés.
func LireFichierEnv(nomFichier string) (map[string]string, error) {
	fichier, err := os.Open(nomFichier)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer fichier.Close()

	valeurs := make(map[string]string)
	scanner := bufio.NewScanner(fichier)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	numero := 0
	for scanner.Scan() {
		numero++
		ligne := strings.TrimSpace(scanner.Text())
		if ligne == "" || strings.HasPrefix(ligne, "#") {
			continue
		}
		if strings.HasPrefix(ligne, "export ") {
			ligne = strings.TrimSpace(strings.TrimPrefix(ligne, "export "))
		}
		cle, valeur, trouve := strings.Cut(ligne, "=")
		if !trouve {
			continue
		}
		cle = strings.TrimSpace(cle)
		if cle == "" {
			continue
		}
		valeurs[cle] = retirerGuillemets(strings.TrimSpace(valeur))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return valeurs, nil
}

// ValeurEnv cherche une variable dans l'environnement, puis dans le fichier
// .env indiqué. L'environnement du processus reste prioritaire.
func ValeurEnv(fichierEnv, nom string) string {
	if valeur := strings.TrimSpace(os.Getenv(nom)); valeur != "" {
		return valeur
	}
	if fichierEnv == "" {
		return ""
	}
	valeurs, err := LireFichierEnv(fichierEnv)
	if err != nil {
		return ""
	}
	return valeurs[nom]
}

// ChargerVariables charge un fichier .env dans l'environnement du processus,
// sans jamais écraser une variable déjà définie : une valeur explicite du shell
// ou de Docker reste prioritaire.
//
// C'est ce qui permet à `go run ./cmd/api` de fonctionner tel quel en
// développement. En production, le fichier est absent ou vide et les variables
// viennent de l'environnement du conteneur. Retourne le nombre de variables
// ajoutées.
func ChargerVariables(nomFichier string) (int, error) {
	valeurs, err := LireFichierEnv(nomFichier)
	if err != nil {
		return 0, err
	}
	ajoutees := 0
	for cle, valeur := range valeurs {
		if strings.TrimSpace(os.Getenv(cle)) != "" {
			continue
		}
		if err := os.Setenv(cle, valeur); err != nil {
			return ajoutees, err
		}
		ajoutees++
	}
	return ajoutees, nil
}

func retirerGuillemets(valeur string) string {
	if len(valeur) >= 2 {
		if (valeur[0] == '"' && valeur[len(valeur)-1] == '"') ||
			(valeur[0] == '\'' && valeur[len(valeur)-1] == '\'') {
			return valeur[1 : len(valeur)-1]
		}
	}
	return valeur
}
