// Package communication délimite les actualités et notifications.
package communication

import (
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/modules/communication/application"
)

type Dependencies struct {
	ClassAnnouncements application.StudentClassAnnouncementsRepository
}

type Module struct {
	unreadClassAnnouncements  *application.CountStudentUnreadClassAnnouncements
	markClassAnnouncementRead *application.MarkStudentClassAnnouncementRead
}

func New(dependencies Dependencies) (*Module, error) {
	if dependencies.ClassAnnouncements == nil {
		return nil, fmt.Errorf("le repository des annonces élève est requis")
	}
	unread, err := application.NewCountStudentUnreadClassAnnouncements(
		dependencies.ClassAnnouncements,
	)
	if err != nil {
		return nil, err
	}
	markRead, err := application.NewMarkStudentClassAnnouncementRead(
		dependencies.ClassAnnouncements,
	)
	if err != nil {
		return nil, err
	}
	return &Module{
		unreadClassAnnouncements:  unread,
		markClassAnnouncementRead: markRead,
	}, nil
}

func (m *Module) CountStudentUnreadClassAnnouncements() *application.CountStudentUnreadClassAnnouncements {
	return m.unreadClassAnnouncements
}

func (m *Module) MarkStudentClassAnnouncementRead() *application.MarkStudentClassAnnouncementRead {
	return m.markClassAnnouncementRead
}
