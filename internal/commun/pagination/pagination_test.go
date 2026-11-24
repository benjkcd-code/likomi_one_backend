package pagination

import "testing"

func TestValiderLimites(t *testing.T) {
	got, err := Valider(0, "")
	if err != nil {
		t.Fatalf("Valider() erreur inattendue: %v", err)
	}
	if got.Limite != 25 {
		t.Fatalf("limite par défaut inattendue: %d", got.Limite)
	}
	if _, err := Valider(101, ""); err == nil {
		t.Fatal("Valider() devait rejeter une limite supérieure à 100")
	}
}
