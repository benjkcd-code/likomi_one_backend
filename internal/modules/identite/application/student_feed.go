package application

import (
	"context"
	"errors"
	"sort"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	FeedScopeNotes     = "notes"
	FeedScopeDocuments = "documents"
	FeedScopeChapters  = "chapters"
	FeedScopeAgenda    = "agenda"
)

var ErrStudentFeedUnavailable = errors.New("lecture du flux élève indisponible")

type StudentFeedRevision struct {
	ClassID            string
	MembershipRevision int64
	Scope              string
	Revision           int64
	UpdatedAt          time.Time
}

type StudentFeedTombstone struct {
	ClassID   string
	Scope     string
	EntityID  string
	DeletedAt time.Time
}

type StudentFeedAlert struct {
	Cursor    int64
	ID        string
	ClassID   string
	Type      string
	Message   string
	CreatedAt time.Time
}

type StudentFeedAlertBatch struct {
	Alerts       []StudentFeedAlert
	NextCursor   int64
	LatestCursor int64
}

type StudentFeedReader interface {
	ListStudentClassFeed(context.Context, domaine.UserID) ([]StudentFeedRevision, error)
	ListStudentClassFeedTombstones(context.Context, domaine.UserID) ([]StudentFeedTombstone, error)
	ListStudentClassFeedAlerts(context.Context, domaine.UserID, *int64) (StudentFeedAlertBatch, error)
}

type StudentFeedChange struct {
	ClassID   string    `json:"class_id"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StudentFeedChanges struct {
	Notes              []StudentFeedChange
	Documents          []StudentFeedChange
	Chapters           []StudentFeedChange
	Agenda             []StudentFeedChange
	Revisions          []StudentFeedRevision
	Alerts             []StudentFeedAlert
	AlertsCursor       int64
	AlertsLatestCursor int64
}

type ReadStudentFeedChanges struct {
	reader StudentFeedReader
}

func NewReadStudentFeedChanges(reader StudentFeedReader) (*ReadStudentFeedChanges, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du flux élève est requis")
	}
	return &ReadStudentFeedChanges{reader: reader}, nil
}

func (uc *ReadStudentFeedChanges) Execute(
	ctx context.Context,
	principal Principal,
	alertsAfter ...*int64,
) (StudentFeedChanges, error) {
	if !principal.IsAuthenticated() {
		return StudentFeedChanges{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return StudentFeedChanges{}, ErrStudentRoleRequired
	}
	revisions, err := uc.reader.ListStudentClassFeed(ctx, principal.UserID())
	if err != nil {
		return StudentFeedChanges{}, err
	}
	var alertCursor *int64
	if len(alertsAfter) > 0 {
		alertCursor = alertsAfter[0]
	}
	alertBatch, err := uc.reader.ListStudentClassFeedAlerts(
		ctx,
		principal.UserID(),
		alertCursor,
	)
	if err != nil {
		return StudentFeedChanges{}, err
	}

	changes := StudentFeedChanges{
		Notes:              []StudentFeedChange{},
		Documents:          []StudentFeedChange{},
		Chapters:           []StudentFeedChange{},
		Agenda:             []StudentFeedChange{},
		Revisions:          revisions,
		Alerts:             alertBatch.Alerts,
		AlertsCursor:       alertBatch.NextCursor,
		AlertsLatestCursor: alertBatch.LatestCursor,
	}
	for _, revision := range revisions {
		change := StudentFeedChange{
			ClassID:   revision.ClassID,
			Revision:  revision.Revision,
			UpdatedAt: revision.UpdatedAt,
		}
		switch revision.Scope {
		case FeedScopeNotes:
			changes.Notes = append(changes.Notes, change)
		case FeedScopeDocuments:
			changes.Documents = append(changes.Documents, change)
		case FeedScopeChapters:
			changes.Chapters = append(changes.Chapters, change)
		case FeedScopeAgenda:
			changes.Agenda = append(changes.Agenda, change)
		}
	}
	sortStudentFeedChanges(changes.Notes)
	sortStudentFeedChanges(changes.Documents)
	sortStudentFeedChanges(changes.Chapters)
	sortStudentFeedChanges(changes.Agenda)
	sort.Slice(changes.Alerts, func(i, j int) bool {
		if changes.Alerts[i].CreatedAt.Equal(changes.Alerts[j].CreatedAt) {
			return changes.Alerts[i].ID < changes.Alerts[j].ID
		}
		return changes.Alerts[i].CreatedAt.Before(changes.Alerts[j].CreatedAt)
	})
	sort.Slice(changes.Revisions, func(i, j int) bool {
		if changes.Revisions[i].ClassID == changes.Revisions[j].ClassID {
			return changes.Revisions[i].Scope < changes.Revisions[j].Scope
		}
		return changes.Revisions[i].ClassID < changes.Revisions[j].ClassID
	})
	return changes, nil
}

func (uc *ReadStudentFeedChanges) ListTombstones(
	ctx context.Context,
	principal Principal,
) ([]StudentFeedTombstone, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	tombstones, err := uc.reader.ListStudentClassFeedTombstones(ctx, principal.UserID())
	if err != nil {
		return nil, err
	}
	sort.Slice(tombstones, func(i, j int) bool {
		if tombstones[i].DeletedAt.Equal(tombstones[j].DeletedAt) {
			if tombstones[i].Scope == tombstones[j].Scope {
				if tombstones[i].ClassID == tombstones[j].ClassID {
					return tombstones[i].EntityID < tombstones[j].EntityID
				}
				return tombstones[i].ClassID < tombstones[j].ClassID
			}
			return tombstones[i].Scope < tombstones[j].Scope
		}
		return tombstones[i].DeletedAt.Before(tombstones[j].DeletedAt)
	})
	return tombstones, nil
}

func sortStudentFeedChanges(changes []StudentFeedChange) {
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].ClassID == changes[j].ClassID {
			return changes[i].Revision < changes[j].Revision
		}
		return changes[i].ClassID < changes[j].ClassID
	})
}
