package application

import (
	"context"
	"errors"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

const (
	StudentNotebookAccessFull            = "full"
	StudentNotebookAccessAwaitingTeacher = "awaiting_teacher"
)

type StudentNotebookSubject struct {
	ID        string
	ClassID   string
	ClassName string
	Name      string
	Teacher   string
	Chapters  []StudentNotebookChapter
}

type StudentNotebookClass struct {
	ID         string
	Name       string
	Level      string
	SchoolName string
	Access     string
}

type StudentNotebookChapter struct {
	ID                       string
	Title                    string
	Weekday                  *int16
	ScheduledOn              *time.Time
	Subchapters              []string
	CompletedSubchapters     []string
	CompletedSubchapterDates map[string]time.Time
	Courses                  []StudentNotebookCourse
	Documents                []StudentNotebookDocument
}

type StudentNotebookCourse struct {
	ID       string
	Title    string
	Content  string
	Summary  string
	Sections []CourseSection
}

type StudentNotebookDocument struct {
	ID       string
	Title    string
	FileName string
	MimeType string
}

type StudentNotebookProfile struct {
	FirstName string
	LastName  string
	Phone     string
	Email     string
	BirthDate string
}

type StudentNotebook struct {
	Profile    StudentNotebookProfile
	ClassName  string
	ClassLevel string
	SchoolName string
	Access     string
	Classes    []StudentNotebookClass
	Subjects   []StudentNotebookSubject
}

type StudentNotebookReader interface {
	ReadStudentNotebook(context.Context, domaine.UserID) (StudentNotebook, error)
}

type ReadStudentNotebook struct {
	reader StudentNotebookReader
}

func NewReadStudentNotebook(reader StudentNotebookReader) (*ReadStudentNotebook, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du cahier élève est requis")
	}
	return &ReadStudentNotebook{reader: reader}, nil
}

func (uc *ReadStudentNotebook) Execute(
	ctx context.Context,
	principal Principal,
) (StudentNotebook, error) {
	if !principal.IsAuthenticated() {
		return StudentNotebook{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return StudentNotebook{}, ErrStudentRoleRequired
	}
	notebook, err := uc.reader.ReadStudentNotebook(ctx, principal.UserID())
	if err != nil {
		return StudentNotebook{}, err
	}
	if notebook.Access == "" {
		notebook.Access = StudentNotebookAccessFull
	}
	if notebook.Subjects == nil {
		notebook.Subjects = []StudentNotebookSubject{}
	}
	if notebook.Classes == nil {
		notebook.Classes = []StudentNotebookClass{}
	}
	for subjectIndex := range notebook.Subjects {
		if notebook.Subjects[subjectIndex].Chapters == nil {
			notebook.Subjects[subjectIndex].Chapters = []StudentNotebookChapter{}
		}
		for chapterIndex := range notebook.Subjects[subjectIndex].Chapters {
			if notebook.Subjects[subjectIndex].Chapters[chapterIndex].Subchapters == nil {
				notebook.Subjects[subjectIndex].Chapters[chapterIndex].Subchapters = []string{}
			}
			if notebook.Subjects[subjectIndex].Chapters[chapterIndex].CompletedSubchapters == nil {
				notebook.Subjects[subjectIndex].Chapters[chapterIndex].CompletedSubchapters = []string{}
			}
			if notebook.Subjects[subjectIndex].Chapters[chapterIndex].CompletedSubchapterDates == nil {
				notebook.Subjects[subjectIndex].Chapters[chapterIndex].CompletedSubchapterDates = map[string]time.Time{}
			}
			if notebook.Subjects[subjectIndex].Chapters[chapterIndex].Courses == nil {
				notebook.Subjects[subjectIndex].Chapters[chapterIndex].Courses = []StudentNotebookCourse{}
			}
			for courseIndex := range notebook.Subjects[subjectIndex].Chapters[chapterIndex].Courses {
				course := &notebook.Subjects[subjectIndex].Chapters[chapterIndex].Courses[courseIndex]
				if course.Sections == nil {
					course.Sections = []CourseSection{}
				}
				for sectionIndex := range course.Sections {
					if course.Sections[sectionIndex].Blocks == nil {
						course.Sections[sectionIndex].Blocks = []CourseBlock{}
					}
				}
			}
			if notebook.Subjects[subjectIndex].Chapters[chapterIndex].Documents == nil {
				notebook.Subjects[subjectIndex].Chapters[chapterIndex].Documents = []StudentNotebookDocument{}
			}
		}
	}
	return notebook, nil
}
