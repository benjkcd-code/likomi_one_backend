package identite

import "testing"

func TestParseRoleAccepteUniquementLesRolesDuSchema(t *testing.T) {
	valid := []Role{RoleStudent, RoleTeacher, RoleParent, RoleSolo}
	for _, expected := range valid {
		got, err := ParseRole(expected.String())
		if err != nil {
			t.Fatalf("ParseRole(%q): %v", expected, err)
		}
		if got != expected {
			t.Fatalf("ParseRole(%q) = %q, attendu %q", expected, got, expected)
		}
	}

	if _, err := ParseRole("admin"); err == nil {
		t.Fatal("un rôle absent du schéma a été accepté")
	}
}
