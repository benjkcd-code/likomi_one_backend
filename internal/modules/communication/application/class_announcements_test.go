package application

import (
	"context"
	"errors"
	"testing"
)

const (
	testStudentID      = "00000000-0000-4000-8000-000000000001"
	testAnnouncementID = "00000000-0000-4000-8000-000000000002"
)

type studentClassAnnouncementsRepositoryStub struct {
	count          int64
	countCalls     int
	marked         bool
	markCalls      int
	studentID      string
	announcementID string
	err            error
}

func (stub *studentClassAnnouncementsRepositoryStub) CountStudentUnreadClassAnnouncements(
	_ context.Context,
	studentID string,
) (int64, error) {
	stub.countCalls++
	stub.studentID = studentID
	return stub.count, stub.err
}

func (stub *studentClassAnnouncementsRepositoryStub) MarkStudentClassAnnouncementRead(
	_ context.Context,
	studentID, announcementID string,
) (bool, error) {
	stub.markCalls++
	stub.studentID = studentID
	stub.announcementID = announcementID
	return stub.marked, stub.err
}

func TestCountStudentUnreadClassAnnouncementsRequiresStudent(t *testing.T) {
	repository := &studentClassAnnouncementsRepositoryStub{count: 4}
	service, err := NewCountStudentUnreadClassAnnouncements(repository)
	if err != nil {
		t.Fatal(err)
	}

	count, err := service.Execute(context.Background(), StudentActor{
		UserID: testStudentID,
		Roles:  []string{"parent"},
	})
	if count != 0 || !errors.Is(err, ErrStudentRoleRequired) || repository.countCalls != 0 {
		t.Fatalf("résultat inattendu: count=%d, err=%v, appels=%d", count, err, repository.countCalls)
	}
}

func TestCountStudentUnreadClassAnnouncementsReturnsRepositoryCount(t *testing.T) {
	repository := &studentClassAnnouncementsRepositoryStub{count: 3}
	service, err := NewCountStudentUnreadClassAnnouncements(repository)
	if err != nil {
		t.Fatal(err)
	}

	count, err := service.Execute(context.Background(), StudentActor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	})
	if err != nil || count != 3 || repository.countCalls != 1 ||
		repository.studentID != testStudentID {
		t.Fatalf("résultat inattendu: count=%d, err=%v, dépôt=%+v", count, err, repository)
	}
}

func TestMarkStudentClassAnnouncementReadRejectsIneligibleAndInvalidIDs(t *testing.T) {
	repository := &studentClassAnnouncementsRepositoryStub{}
	service, err := NewMarkStudentClassAnnouncementRead(repository)
	if err != nil {
		t.Fatal(err)
	}

	err = service.Execute(context.Background(), StudentActor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	}, "not-a-uuid")
	if !errors.Is(err, ErrClassAnnouncementNotFound) || repository.markCalls != 0 {
		t.Fatalf("l'identifiant invalide doit être rejeté avant le dépôt: %v", err)
	}

	err = service.Execute(context.Background(), StudentActor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	}, testAnnouncementID)
	if !errors.Is(err, ErrClassAnnouncementNotFound) || repository.markCalls != 1 {
		t.Fatalf("l'annonce hors cible doit être introuvable: %v", err)
	}
}

func TestMarkStudentClassAnnouncementReadUsesAuthenticatedStudent(t *testing.T) {
	repository := &studentClassAnnouncementsRepositoryStub{marked: true}
	service, err := NewMarkStudentClassAnnouncementRead(repository)
	if err != nil {
		t.Fatal(err)
	}

	err = service.Execute(context.Background(), StudentActor{
		UserID: testStudentID,
		Roles:  []string{"student"},
	}, " "+testAnnouncementID+" ")
	if err != nil || repository.studentID != testStudentID ||
		repository.announcementID != testAnnouncementID {
		t.Fatalf("la lecture n'a pas été enregistrée pour l'élève authentifié: %v, dépôt=%+v", err, repository)
	}
}
