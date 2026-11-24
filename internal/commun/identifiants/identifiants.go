package identifiants

import (
	"crypto/rand"
	"fmt"
)

// NouveauUUID produit un identifiant UUID v4 sans dépendance de génération supplémentaire.
func NouveauUUID() ([16]byte, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return id, fmt.Errorf("générer un identifiant: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id, nil
}
