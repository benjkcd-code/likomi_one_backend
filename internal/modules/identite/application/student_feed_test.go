package application

import (
	"context"
	"errors"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type studentFeedReaderStub struct {
	revisions  []StudentFeedRevision
	tombstones []StudentFeedTombstone
	alerts     StudentFeedAlertBatch
	err        error
	calls      int
	studentID  domaine.UserID
}

func (s *studentFeedReaderStub) ListStudentClassFeed(
	_ context.Context,
	studentID domaine.UserID,
) ([]StudentFeedRevision, error) {
	s.calls++
	s.studentID = studentID
	return s.revisions, s.err
}

func (s *studentFeedReaderStub) ListStudentClassFeedTombstones(
	_ context.Context,
	_ domaine.UserID,
) ([]StudentFeedTombstone, error) {
	return s.tombstones, s.err
}

func (s *studentFeedReaderStub) ListStudentClassFeedAlerts(
	_ context.Context,
	_ domaine.UserID,
	_ *int64,
) (StudentFeedAlertBatch, error) {
	return s.alerts, s.err
}

func TestReadStudentFeedChangesRequiresStudent(t *testing.T) {
	reader := &studentFeedReaderStub{}
	service, err := NewReadStudentFeedChanges(reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), teacherPrincipal()); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("Execute() = %v, attendu ErrStudentRoleRequired", err)
	}
	if reader.calls != 0 {
		t.Fatal("le lecteur ne doit pas être appelé pour un enseignant")
	}
}

func TestReadStudentFeedChangesGroupsDomainsAndTombstones(t *testing.T) {
	now := time.Now().UTC()
	reader := &studentFeedReaderStub{
		revisions: []StudentFeedRevision{
			{ClassID: "class-1", Scope: FeedScopeNotes, Revision: 3, UpdatedAt: now},
			{ClassID: "class-1", Scope: FeedScopeDocuments, Revision: 5, UpdatedAt: now},
			{ClassID: "class-1", Scope: FeedScopeChapters, Revision: 7, UpdatedAt: now},
			{ClassID: "class-1", Scope: FeedScopeAgenda, Revision: 9, UpdatedAt: now},
		},
		tombstones: []StudentFeedTombstone{{
			ClassID:   "class-1",
			Scope:     FeedScopeDocuments,
			EntityID:  "document-1",
			DeletedAt: now,
		}},
		alerts: StudentFeedAlertBatch{
			Alerts: []StudentFeedAlert{{
				ID: "alert-1", ClassID: "class-1", Type: "announcement",
				Message: "Une annonce est disponible.", CreatedAt: now,
			}},
			NextCursor: 4, LatestCursor: 4,
		},
	}
	service, err := NewReadStudentFeedChanges(reader)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := service.Execute(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Notes) != 1 || len(changes.Documents) != 1 ||
		len(changes.Chapters) != 1 || len(changes.Agenda) != 1 ||
		len(changes.Revisions) != 4 || len(changes.Alerts) != 1 {
		t.Fatalf("groupes inattendus: %+v", changes)
	}
	if reader.calls != 1 {
		t.Fatalf("lectures = %d, attendu 1", reader.calls)
	}
	if reader.studentID.String() != testUserID {
		t.Fatalf("identifiant transmis = %q, attendu l'élève authentifié", reader.studentID)
	}
	tombstones, err := service.ListTombstones(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if err != nil || len(tombstones) != 1 {
		t.Fatalf("tombstones = %+v, erreur = %v", tombstones, err)
	}
}
