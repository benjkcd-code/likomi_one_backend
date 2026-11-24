package pagination

import "fmt"

// Parametres valide une pagination par limite et curseur opaque.
type Parametres struct {
	Limite  int
	Curseur string
}

// Valider applique la limite par défaut et la limite maximale.
func Valider(limite int, curseur string) (Parametres, error) {
	if limite == 0 {
		limite = 25
	}
	if limite < 1 || limite > 100 {
		return Parametres{}, fmt.Errorf("la limite doit être comprise entre 1 et 100")
	}
	if len(curseur) > 512 {
		return Parametres{}, fmt.Errorf("le curseur dépasse la taille maximale")
	}
	return Parametres{Limite: limite, Curseur: curseur}, nil
}
