package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

func TestClassMembershipNeedsActivation(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  genere.ClassMembershipStatus
		readErr error
		want    bool
	}{
		{
			name:    "première adhésion",
			readErr: pgx.ErrNoRows,
			want:    true,
		},
		{
			name:   "adhésion active",
			status: genere.ClassMembershipStatusActive,
			want:   false,
		},
		{
			name:   "adhésion refusée à réactiver",
			status: genere.ClassMembershipStatusRefused,
			want:   true,
		},
		{
			name:   "demande en attente à activer",
			status: genere.ClassMembershipStatusPending,
			want:   true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := classMembershipNeedsActivation(test.status, test.readErr)
			if got != test.want {
				t.Fatalf("classMembershipNeedsActivation() = %t, attendu %t", got, test.want)
			}
		})
	}
}
