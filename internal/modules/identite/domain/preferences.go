package identite

import (
	"encoding/json"
	"time"
)

type Preferences struct {
	UserID        UserID
	LastSubjectID *string
	LearningStyle json.RawMessage
	UpdatedAt     time.Time
}
