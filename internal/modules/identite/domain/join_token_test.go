package identite

import "testing"

func TestNormalizeClassJoinCodeAccepteLesDeuxFormats(t *testing.T) {
	for _, valeur := range []string{"AB3D7K9M", "ab3d-7k9m", " AB3D-7K9M "} {
		normalise, err := NormalizeClassJoinCode(valeur)
		if err != nil {
			t.Fatalf("%q refusé: %v", valeur, err)
		}
		if normalise != "AB3D7K9M" {
			t.Fatalf("%q normalisé en %q", valeur, normalise)
		}
	}
}

func TestNormalizeClassJoinCodeRefuseLesCodesTropCourts(t *testing.T) {
	// Un code à 6 caractères correspond à l'ancien format de démonstration.
	for _, valeur := range []string{"K7P-2QX", "AB3D7K9", "AB3D7K9MX", ""} {
		if _, err := NormalizeClassJoinCode(valeur); err == nil {
			t.Fatalf("%q devait être refusé", valeur)
		}
	}
}

func TestHashClassJoinCodeEstStable(t *testing.T) {
	premier, err := HashClassJoinCode("AB3D-7K9M")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashClassJoinCode("ab3d7k9m")
	if err != nil {
		t.Fatal(err)
	}
	if premier != second || len(premier) != 64 {
		t.Fatalf("empreintes incohérentes: %q %q", premier, second)
	}
}

func TestGenerateJoinTokenProduitUnJetonEtSonEmpreinte(t *testing.T) {
	token, hash, err := GenerateJoinToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 {
		t.Fatalf("jeton trop court: %q", token)
	}
	recalcule, err := HashJoinToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if recalcule != hash {
		t.Fatalf("empreinte = %q, attendue %q", recalcule, hash)
	}

	autre, _, err := GenerateJoinToken()
	if err != nil {
		t.Fatal(err)
	}
	if autre == token {
		t.Fatal("deux jetons ne doivent jamais être identiques")
	}
}

func TestHashJoinTokenRefuseUnJetonVide(t *testing.T) {
	if _, err := HashJoinToken(""); err == nil {
		t.Fatal("un jeton vide devait être refusé")
	}
}
