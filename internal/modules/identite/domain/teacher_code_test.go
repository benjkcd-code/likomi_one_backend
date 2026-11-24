package identite

import (
	"strings"
	"testing"
)

func TestGenerateTeacherCodeIsReadableAndHashable(t *testing.T) {
	code, hash, err := GenerateTeacherCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.ReplaceAll(code, "-", "")) != teacherCodeLength || len(hash) != 64 {
		t.Fatalf("format inattendu pour le code généré")
	}
	normalized, err := NormalizeTeacherCode(strings.ToLower(code))
	if err != nil {
		t.Fatal(err)
	}
	expectedHash, err := HashTeacherCode(normalized)
	if err != nil {
		t.Fatal(err)
	}
	if expectedHash != hash {
		t.Fatal("le code généré et son empreinte ne correspondent pas")
	}
}

func TestNormalizeTeacherCodeRejectsInvalidCharactersAndLengths(t *testing.T) {
	for _, value := range []string{"ABC", "IIII-OOOO-1111-2222", "ABCD EFGH JKLM NOPQ"} {
		if _, err := NormalizeTeacherCode(value); err == nil {
			t.Fatalf("le code invalide %q a été accepté", value)
		}
	}
}
