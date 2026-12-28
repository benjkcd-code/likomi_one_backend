package application

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

var (
	ErrUnauthenticated           = errors.New("session non valide")
	ErrStudentRoleRequired       = errors.New("le rôle élève est requis")
	ErrClassAnnouncementNotFound = errors.New("l'annonce est introuvable")
)

var uuidPattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

type StudentActor struct {
	UserID string
	Roles  []string
}

func (actor StudentActor) isAuthenticated() bool {
	return uuidPattern.MatchString(actor.UserID)
}

func (actor StudentActor) isStudent() bool {
	for _, role := range actor.Roles {
		if role == "student" {
			return true
		}
	}
	return false
}

type StudentClassAnnouncementsRepository interface {
	CountStudentUnreadClassAnnouncements(context.Context, string) (int64, error)
	MarkStudentClassAnnouncementRead(context.Context, string, string) (bool, error)
}

type CountStudentUnreadClassAnnouncements struct {
	repository StudentClassAnnouncementsRepository
}

func NewCountStudentUnreadClassAnnouncements(
	repository StudentClassAnnouncementsRepository,
) (*CountStudentUnreadClassAnnouncements, error) {
	if repository == nil {
		return nil, errors.New("le lecteur des annonces élève est requis")
	}
	return &CountStudentUnreadClassAnnouncements{repository: repository}, nil
}

func (uc *CountStudentUnreadClassAnnouncements) Execute(
	ctx context.Context,
	actor StudentActor,
) (int64, error) {
	if !actor.isAuthenticated() {
		return 0, ErrUnauthenticated
	}
	if !actor.isStudent() {
		return 0, ErrStudentRoleRequired
	}
	return uc.repository.CountStudentUnreadClassAnnouncements(ctx, actor.UserID)
}

type MarkStudentClassAnnouncementRead struct {
	repository StudentClassAnnouncementsRepository
}

func NewMarkStudentClassAnnouncementRead(
	repository StudentClassAnnouncementsRepository,
) (*MarkStudentClassAnnouncementRead, error) {
	if repository == nil {
		return nil, errors.New("l'enregistreur des lectures d'annonces est requis")
	}
	return &MarkStudentClassAnnouncementRead{repository: repository}, nil
}

func (uc *MarkStudentClassAnnouncementRead) Execute(
	ctx context.Context,
	actor StudentActor,
	announcementID string,
) error {
	if !actor.isAuthenticated() {
		return ErrUnauthenticated
	}
	if !actor.isStudent() {
		return ErrStudentRoleRequired
	}
	announcementID = strings.TrimSpace(announcementID)
	if !uuidPattern.MatchString(announcementID) {
		return ErrClassAnnouncementNotFound
	}
	eligible, err := uc.repository.MarkStudentClassAnnouncementRead(
		ctx,
		actor.UserID,
		announcementID,
	)
	if err != nil {
		return err
	}
	if !eligible {
		return ErrClassAnnouncementNotFound
	}
	return nil
}
