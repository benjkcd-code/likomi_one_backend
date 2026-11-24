package identite

import "testing"

func TestParseUserIDNormaliseEtValideUUID(t *testing.T) {
	id, err := ParseUserID("A1B2C3D4-E5F6-4711-8910-111213141516")
	if err != nil {
		t.Fatalf("ParseUserID() erreur inattendue: %v", err)
	}
	if got, want := id.String(), "a1b2c3d4-e5f6-4711-8910-111213141516"; got != want {
		t.Fatalf("identifiant normalisé = %q, attendu %q", got, want)
	}
}

func TestParseUserIDRejetteUUIDInvalide(t *testing.T) {
	if _, err := ParseUserID("not-a-uuid"); err == nil {
		t.Fatal("ParseUserID() devait rejeter un UUID invalide")
	}
}
