package postgres

import (
	"context"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// ReadClassStudents renvoie les élèves acceptés d'une classe gérée par le
// professeur. Une classe étrangère produit une liste vide plutôt qu'une erreur :
// le détail de la classe a déjà révélé son existence ou non.
func (r *Repository) ReadClassStudents(
	ctx context.Context,
	teacherID domaine.UserID,
	classID string,
) ([]application.ClassStudent, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return nil, err
	}
	classUUID, err := uuidValue(classID)
	if err != nil {
		return nil, application.ErrTeacherCourseNotFound
	}

	if _, err := r.classManagedBy(ctx, teacherID, classID); err != nil {
		return nil, err
	}

	rows, err := r.queries.ListClassStudents(ctx, genere.ListClassStudentsParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return nil, fmt.Errorf("lister les élèves de la classe: %w", err)
	}

	students := make([]application.ClassStudent, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.StudentUserID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de l'élève: %w", err)
		}
		joinedAt := row.RequestedAt.Time
		if row.DecidedAt.Valid {
			joinedAt = row.DecidedAt.Time
		}
		student := application.ClassStudent{
			ID:        id,
			FirstName: row.FirstName,
			LastName:  row.LastName,
			JoinedAt:  joinedAt,
		}
		if row.Gender.Valid {
			student.Gender = row.Gender.String
		}
		if row.BirthDate.Valid {
			birthDate := row.BirthDate.Time
			student.BirthDate = &birthDate
		}
		students = append(students, student)
	}
	return students, nil
}
