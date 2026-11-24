package configuration

import (
	"os"
	"path/filepath"
	"testing"
)

func ecrireFichierEnv(t *testing.T, contenu string) string {
	t.Helper()
	chemin := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(chemin, []byte(contenu), 0o600); err != nil {
		t.Fatal(err)
	}
	return chemin
}

func TestLireFichierEnvIgnoreCommentairesEtEspaces(t *testing.T) {
	chemin := ecrireFichierEnv(t, `# un commentaire
DATABASE_URL="postgres://user:mot@hote:5432/base?sslmode=require"

SUPABASE_URL = https://projet.supabase.co
export SUPABASE_SERVICE_ROLE_KEY='cle-secrete'
ligne sans egal
= valeur orpheline
`)

	valeurs, err := LireFichierEnv(chemin)
	if err != nil {
		t.Fatalf("LireFichierEnv() erreur inattendue: %v", err)
	}

	for cle, attendu := range map[string]string{
		"DATABASE_URL":              "postgres://user:mot@hote:5432/base?sslmode=require",
		"SUPABASE_URL":              "https://projet.supabase.co",
		"SUPABASE_SERVICE_ROLE_KEY": "cle-secrete",
	} {
		if valeurs[cle] != attendu {
			t.Fatalf("%s = %q, attendu %q", cle, valeurs[cle], attendu)
		}
	}
	if _, existe := valeurs["ligne sans egal"]; existe {
		t.Fatal("une ligne sans « = » ne doit pas être conservée")
	}
	if len(valeurs) != 3 {
		t.Fatalf("valeurs lues = %d", len(valeurs))
	}
}

func TestLireFichierEnvAbsentRendNil(t *testing.T) {
	valeurs, err := LireFichierEnv(filepath.Join(t.TempDir(), "absent.env"))
	if err != nil || valeurs != nil {
		t.Fatalf("valeurs=%v erreur=%v", valeurs, err)
	}
}

func TestValeurEnvPrefereEnvironnementPuisFichier(t *testing.T) {
	chemin := ecrireFichierEnv(t, "SAC_TEST_CLE=fichier\n")
	t.Setenv("SAC_TEST_CLE", "")
	if got := ValeurEnv(chemin, "SAC_TEST_CLE"); got != "fichier" {
		t.Fatalf("valeur du fichier = %q", got)
	}

	t.Setenv("SAC_TEST_CLE", "environnement")
	if got := ValeurEnv(chemin, "SAC_TEST_CLE"); got != "environnement" {
		t.Fatalf("l'environnement devrait primer, obtenu %q", got)
	}

	if got := ValeurEnv(chemin, "SAC_TEST_ABSENTE"); got != "" {
		t.Fatalf("variable absente = %q", got)
	}
}

func TestChargerVariablesNAcrassePasLEnvironnement(t *testing.T) {
	chemin := ecrireFichierEnv(t, "SAC_TEST_A=fichier\nSAC_TEST_B=fichier\n")
	t.Setenv("SAC_TEST_A", "shell")

	ajoutees, err := ChargerVariables(chemin)
	if err != nil {
		t.Fatalf("ChargerVariables() erreur inattendue: %v", err)
	}
	if ajoutees != 1 {
		t.Fatalf("variables ajoutees = %d, attendu 1", ajoutees)
	}
	if got := os.Getenv("SAC_TEST_A"); got != "shell" {
		t.Fatalf("valeur du shell ecrasee: %q", got)
	}
	if got := os.Getenv("SAC_TEST_B"); got != "fichier" {
		t.Fatalf("variable du fichier non chargee: %q", got)
	}
}

func TestChargerVariablesFichierAbsent(t *testing.T) {
	ajoutees, err := ChargerVariables(filepath.Join(t.TempDir(), "absent.env"))
	if err != nil || ajoutees != 0 {
		t.Fatalf("ajoutees=%d erreur=%v", ajoutees, err)
	}
}
