package application

import (
	"context"
	"testing"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type reminderSyncRepositoryStub struct {
	operations []ReminderSyncOperation
}

func (s *reminderSyncRepositoryStub) PushReminderOperations(
	_ context.Context,
	_ string,
	operations []ReminderSyncOperation,
) ([]ReminderSyncResult, int64, error) {
	s.operations = operations
	return nil, 0, nil
}

func (*reminderSyncRepositoryStub) PullReminderChanges(
	context.Context,
	string,
	int64,
	int,
) ([]ReminderSyncChange, int64, error) {
	return nil, 0, nil
}

func TestReminderSyncAcceptsDeleteOfUnpushedReminder(t *testing.T) {
	repository := &reminderSyncRepositoryStub{}
	service, err := NewReminderSync(repository)
	if err != nil {
		t.Fatalf("NewReminderSync() erreur inattendue: %v", err)
	}
	principal := Principal{
		userID:    domaine.UserID("11111111-1111-4111-8111-111111111111"),
		sessionID: domaine.SessionID("22222222-2222-4222-8222-222222222222"),
	}

	_, _, err = service.Push(context.Background(), principal, []ReminderSyncOperation{
		{
			OperationID: "33333333-3333-4333-8333-333333333333",
			ClientID:    "client-reminder",
			Kind:        "delete",
			BaseVersion: 0,
		},
	})
	if err != nil {
		t.Fatalf("Push() a rejeté une suppression locale non envoyée: %v", err)
	}
	if len(repository.operations) != 1 || repository.operations[0].BaseVersion != 0 {
		t.Fatalf("l'opération de suppression transmise est incorrecte: %+v", repository.operations)
	}
}
