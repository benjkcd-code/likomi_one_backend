package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/base_de_donnees/genere"
)

// ListTeacherCourses renvoie les cours du professeur avec leurs sections et
// leurs blocs, en trois requêtes plutôt qu'une par cours.
func (r *Repository) ListTeacherCourses(
	ctx context.Context,
	teacherID domaine.UserID,
) ([]application.TeacherCourse, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListTeacherCourses(ctx, teacherUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les cours du professeur: %w", err)
	}
	sectionRows, err := r.queries.ListTeacherCourseSections(ctx, teacherUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les sections des cours du professeur: %w", err)
	}
	blockRows, err := r.queries.ListTeacherCourseBlocks(ctx, teacherUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les blocs des cours du professeur: %w", err)
	}
	sourceRows, err := r.queries.ListTeacherCourseSources(ctx, teacherUUID)
	if err != nil && !tableAbsente(err) {
		return nil, fmt.Errorf("lister les sources des cours du professeur: %w", err)
	}

	sourcesByCourse := make(map[pgtype.UUID][]string, len(sourceRows))
	for _, source := range sourceRows {
		sourceID, err := uuidString(source.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de la source: %w", err)
		}
		sourcesByCourse[source.CourseID] = append(sourcesByCourse[source.CourseID], sourceID)
	}

	blocksBySection := make(map[pgtype.UUID][]genere.CourseBlock, len(sectionRows))
	for _, block := range blockRows {
		blocksBySection[block.SectionID] = append(blocksBySection[block.SectionID], block)
	}
	sectionsByCourse := make(map[pgtype.UUID][]application.CourseSection, len(rows))
	for _, section := range sectionRows {
		sectionsByCourse[section.CourseID] = append(
			sectionsByCourse[section.CourseID],
			application.CourseSection{
				Title:  section.Title,
				Blocks: courseBlocks(blocksBySection[section.ID]),
			},
		)
	}

	courses := make([]application.TeacherCourse, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du cours: %w", err)
		}
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
		}
		sections := sectionsByCourse[row.ID]
		if sections == nil {
			sections = []application.CourseSection{}
		}
		courses = append(courses, application.TeacherCourse{
			ID:        id,
			ClassID:   classID,
			Title:     row.Title,
			Validated: row.Status == "published",
			Sections:  sections,
			SourceIDs: sourcesByCourse[row.ID],
		})
	}
	return courses, nil
}

// ListStudentCourses renvoie uniquement les cours publiés des classes actives
// de l'élève connecté.
func (r *Repository) ListStudentCourses(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentCourse, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}

	rows, err := r.queries.ListStudentCourses(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les cours publiés de l'élève: %w", err)
	}
	sectionRows, err := r.queries.ListStudentCourseSections(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les sections des cours de l'élève: %w", err)
	}
	blockRows, err := r.queries.ListStudentCourseBlocks(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lister les blocs des cours de l'élève: %w", err)
	}

	blocksBySection := make(map[pgtype.UUID][]genere.CourseBlock, len(sectionRows))
	for _, block := range blockRows {
		blocksBySection[block.SectionID] = append(blocksBySection[block.SectionID], block)
	}
	sectionsByCourse := make(map[pgtype.UUID][]application.CourseSection, len(rows))
	for _, section := range sectionRows {
		sectionsByCourse[section.CourseID] = append(
			sectionsByCourse[section.CourseID],
			application.CourseSection{
				Title:  section.Title,
				Blocks: courseBlocks(blocksBySection[section.ID]),
			},
		)
	}

	courses := make([]application.StudentCourse, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.ID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant du cours élève: %w", err)
		}
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de classe du cours élève: %w", err)
		}
		sections := sectionsByCourse[row.ID]
		if sections == nil {
			sections = []application.CourseSection{}
		}
		courses = append(courses, application.StudentCourse{
			ID:        id,
			ClassID:   classID,
			ClassName: row.ClassName,
			Title:     row.Title,
			Sections:  sections,
		})
	}
	return courses, nil
}

func (r *Repository) ListStudentSchedule(
	ctx context.Context,
	studentID domaine.UserID,
) ([]application.StudentScheduleSlot, error) {
	studentUUID, err := uuidValue(studentID.String())
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListStudentSchedule(ctx, studentUUID)
	if err != nil {
		return nil, fmt.Errorf("lire l'emploi du temps de l'élève: %w", err)
	}
	slots := make([]application.StudentScheduleSlot, 0, len(rows))
	for _, row := range rows {
		id, err := uuidString(row.SubjectID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de la matière de l'emploi du temps: %w", err)
		}
		classID, err := uuidString(row.ClassID)
		if err != nil {
			return nil, fmt.Errorf("convertir l'identifiant de la classe de l'emploi du temps: %w", err)
		}
		slots = append(slots, application.StudentScheduleSlot{
			ID:        id,
			ClassID:   classID,
			ClassName: row.ClassName,
			Subject:   row.Subject,
			Teacher:   row.Teacher,
			Weekday:   row.Weekday,
			Time:      row.TimeLabel,
			Room:      row.Room,
		})
	}
	return slots, nil
}

// CreateTeacherCourse enregistre un nouveau cours pour une classe du professeur.
func (r *Repository) CreateTeacherCourse(
	ctx context.Context,
	teacherID domaine.UserID,
	input application.TeacherCourseInput,
) (application.TeacherCourse, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.TeacherCourse{}, err
	}
	classUUID, err := uuidValue(input.ClassID)
	if err != nil {
		return application.TeacherCourse{}, application.ErrInvalidTeacherCourse
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("ouvrir la transaction du cours: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	allowed, err := queries.TeacherCanManageClass(ctx, genere.TeacherCanManageClassParams{
		ClassID:       classUUID,
		TeacherUserID: teacherUUID,
	})
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("vérifier la classe du professeur: %w", err)
	}
	if !allowed {
		return application.TeacherCourse{}, application.ErrTeacherCourseClassNotAssigned
	}

	row, err := queries.CreateTeacherCourse(ctx, genere.CreateTeacherCourseParams{
		ClassID:   classUUID,
		CreatedBy: teacherUUID,
		Title:     input.Title,
		Validated: input.Validated,
	})
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("créer le cours du professeur: %w", err)
	}
	if err := createCourseSections(ctx, queries, row.ID, input.Sections); err != nil {
		return application.TeacherCourse{}, err
	}
	if err := replaceCourseSources(ctx, queries, teacherUUID, row.ID, input.SourceIDs); err != nil {
		return application.TeacherCourse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.TeacherCourse{}, fmt.Errorf("valider la création du cours: %w", err)
	}

	course, err := courseFromRow(row.ID, row.ClassID, row.Title, row.Status, input.Sections, input.SourceIDs)
	if err != nil {
		return application.TeacherCourse{}, err
	}
	return course, nil
}

// UpdateTeacherCourse remplace le contenu d'un cours possédé par le professeur.
func (r *Repository) UpdateTeacherCourse(
	ctx context.Context,
	teacherID domaine.UserID,
	courseID string,
	input application.TeacherCourseInput,
) (application.TeacherCourse, error) {
	teacherUUID, err := uuidValue(teacherID.String())
	if err != nil {
		return application.TeacherCourse{}, err
	}
	courseUUID, err := uuidValue(courseID)
	if err != nil {
		return application.TeacherCourse{}, application.ErrTeacherCourseNotFound
	}

	var classUUID pgtype.UUID
	if input.ClassID != "" {
		classUUID, err = uuidValue(input.ClassID)
		if err != nil {
			return application.TeacherCourse{}, application.ErrInvalidTeacherCourse
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("ouvrir la transaction du cours: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	if input.ClassID != "" {
		allowed, err := queries.TeacherCanManageClass(ctx, genere.TeacherCanManageClassParams{
			ClassID:       classUUID,
			TeacherUserID: teacherUUID,
		})
		if err != nil {
			return application.TeacherCourse{}, fmt.Errorf("vérifier la nouvelle classe du professeur: %w", err)
		}
		if !allowed {
			return application.TeacherCourse{}, application.ErrTeacherCourseClassNotAssigned
		}
	}

	row, err := queries.UpdateTeacherCourse(ctx, genere.UpdateTeacherCourseParams{
		ClassID:       classUUID,
		Title:         input.Title,
		Validated:     input.Validated,
		CourseID:      courseUUID,
		TeacherUserID: teacherUUID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return application.TeacherCourse{}, application.ErrTeacherCourseNotFound
	}
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("mettre à jour le cours du professeur: %w", err)
	}
	if err := queries.DeleteCourseSections(ctx, row.ID); err != nil {
		return application.TeacherCourse{}, fmt.Errorf("remplacer les sections du cours: %w", err)
	}
	if err := createCourseSections(ctx, queries, row.ID, input.Sections); err != nil {
		return application.TeacherCourse{}, err
	}
	if err := replaceCourseSources(ctx, queries, teacherUUID, row.ID, input.SourceIDs); err != nil {
		return application.TeacherCourse{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.TeacherCourse{}, fmt.Errorf("valider la mise à jour du cours: %w", err)
	}

	course, err := courseFromRow(row.ID, row.ClassID, row.Title, row.Status, input.Sections, input.SourceIDs)
	if err != nil {
		return application.TeacherCourse{}, err
	}
	return course, nil
}

func createCourseSections(
	ctx context.Context,
	queries *genere.Queries,
	courseID pgtype.UUID,
	sections []application.CourseSection,
) error {
	for sectionIndex, section := range sections {
		sectionID, err := queries.CreateCourseSection(ctx, genere.CreateCourseSectionParams{
			CourseID:  courseID,
			Title:     section.Title,
			SortOrder: int32(sectionIndex),
		})
		if err != nil {
			return fmt.Errorf("créer la section du cours: %w", err)
		}
		for blockIndex, block := range section.Blocks {
			err := queries.CreateCourseBlock(ctx, genere.CreateCourseBlockParams{
				SectionID:  sectionID,
				Kind:       block.Kind,
				Body:       block.Text,
				Attachment: block.Attachment,
				Answer:     block.Answer,
				SortOrder:  int32(blockIndex),
			})
			if err != nil {
				return fmt.Errorf("créer le bloc du cours: %w", err)
			}
		}
	}
	return nil
}

func courseBlocks(rows []genere.CourseBlock) []application.CourseBlock {
	blocks := make([]application.CourseBlock, 0, len(rows))
	for _, row := range rows {
		blocks = append(blocks, application.CourseBlock{
			Kind:       row.Kind,
			Text:       row.Body,
			Attachment: row.Attachment,
			Answer:     row.Answer,
		})
	}
	return blocks
}

func courseFromRow(
	id, classID pgtype.UUID,
	title string,
	status string,
	sections []application.CourseSection,
	sourceIDs []string,
) (application.TeacherCourse, error) {
	courseID, err := uuidString(id)
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("convertir l'identifiant du cours: %w", err)
	}
	classValue, err := uuidString(classID)
	if err != nil {
		return application.TeacherCourse{}, fmt.Errorf("convertir l'identifiant de la classe: %w", err)
	}
	if sourceIDs == nil {
		sourceIDs = []string{}
	}
	return application.TeacherCourse{
		ID:        courseID,
		ClassID:   classValue,
		Title:     title,
		Validated: status == "published",
		Sections:  sections,
		SourceIDs: sourceIDs,
	}, nil
}
