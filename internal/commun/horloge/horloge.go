package horloge

import "time"

// Horloge permet aux cas d'utilisation de contrôler le temps sans dépendre de l'horloge système.
type Horloge interface {
	Maintenant() time.Time
}

// Systeme fournit l'horloge réelle.
type Systeme struct{}

// Maintenant retourne l'heure UTC courante.
func (Systeme) Maintenant() time.Time {
	return time.Now().UTC()
}
