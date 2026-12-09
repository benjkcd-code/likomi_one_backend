package postgres

import (
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

func TestHashReminderSyncOperationIsStableAndCoversPayload(t *testing.T) {
	base := application.ReminderSyncOperation{
		ClientID: "client-1", Kind: "upsert", BaseVersion: 3,
		Title: "Réviser", RemindAt: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC),
	}
	first, err := hashReminderSyncOperation(base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashReminderSyncOperation(base)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("le même contenu doit produire la même empreinte")
	}

	changed := base
	changed.Title = "Autre contenu"
	third, err := hashReminderSyncOperation(changed)
	if err != nil {
		t.Fatal(err)
	}
	if first == third {
		t.Fatal("un contenu différent doit produire une empreinte différente")
	}
}
