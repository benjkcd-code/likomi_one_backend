package application

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrInvalidReminderSync = errors.New("la synchronisation des rappels est invalide")
var ErrReminderSyncOperationIDReused = errors.New("identifiant d'opération réutilisé avec un contenu différent")

const maxReminderSyncOperations = 100

type ReminderSyncOperation struct {
	OperationID string    `json:"operation_id"`
	ClientID    string    `json:"client_id"`
	Kind        string    `json:"operation"`
	BaseVersion int32     `json:"base_version"`
	Title       string    `json:"title"`
	RemindAt    time.Time `json:"remind_at"`
	Done        bool      `json:"done"`
}

type SyncedReminder struct {
	ID        string     `json:"id"`
	ClientID  string     `json:"client_id"`
	Title     string     `json:"title"`
	RemindAt  time.Time  `json:"remind_at"`
	Done      bool       `json:"done"`
	Version   int32      `json:"version"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type ReminderSyncResult struct {
	OperationID string          `json:"operation_id"`
	Status      string          `json:"status"`
	Reminder    *SyncedReminder `json:"reminder"`
}

type ReminderSyncChange struct {
	Cursor    int64          `json:"cursor"`
	Operation string         `json:"operation"`
	Reminder  SyncedReminder `json:"reminder"`
}

type ReminderSyncRepository interface {
	PushReminderOperations(
		context.Context,
		string,
		[]ReminderSyncOperation,
	) ([]ReminderSyncResult, int64, error)
	PullReminderChanges(
		context.Context,
		string,
		int64,
		int,
	) ([]ReminderSyncChange, int64, error)
}

type ReminderSync struct {
	repository ReminderSyncRepository
}

func NewReminderSync(repository ReminderSyncRepository) (*ReminderSync, error) {
	if repository == nil {
		return nil, errors.New("le repository de synchronisation des rappels est requis")
	}
	return &ReminderSync{repository: repository}, nil
}

func (s *ReminderSync) Push(
	ctx context.Context,
	principal Principal,
	operations []ReminderSyncOperation,
) ([]ReminderSyncResult, int64, error) {
	if !principal.IsAuthenticated() {
		return nil, 0, ErrUnauthenticated
	}
	if len(operations) == 0 || len(operations) > maxReminderSyncOperations {
		return nil, 0, ErrInvalidReminderSync
	}
	for i := range operations {
		operation := &operations[i]
		operation.OperationID = strings.ToLower(strings.TrimSpace(operation.OperationID))
		operation.ClientID = strings.TrimSpace(operation.ClientID)
		operation.Kind = strings.TrimSpace(operation.Kind)
		operation.Title = strings.TrimSpace(operation.Title)
		if !uuidPattern.MatchString(operation.OperationID) ||
			operation.ClientID == "" ||
			len(operation.ClientID) > 100 ||
			operation.BaseVersion < 0 {
			return nil, 0, ErrInvalidReminderSync
		}
		switch operation.Kind {
		case "upsert":
			if operation.Title == "" ||
				len([]rune(operation.Title)) > 200 ||
				operation.RemindAt.IsZero() {
				return nil, 0, ErrInvalidReminderSync
			}
			operation.RemindAt = operation.RemindAt.UTC()
		case "delete":
		default:
			return nil, 0, ErrInvalidReminderSync
		}
	}
	return s.repository.PushReminderOperations(
		ctx,
		principal.UserID().String(),
		operations,
	)
}

func (s *ReminderSync) Pull(
	ctx context.Context,
	principal Principal,
	cursor int64,
	limit int,
) ([]ReminderSyncChange, int64, error) {
	if !principal.IsAuthenticated() {
		return nil, 0, ErrUnauthenticated
	}
	if cursor < 0 || limit < 1 || limit > 500 {
		return nil, 0, ErrInvalidReminderSync
	}
	return s.repository.PullReminderChanges(
		ctx,
		principal.UserID().String(),
		cursor,
		limit,
	)
}
