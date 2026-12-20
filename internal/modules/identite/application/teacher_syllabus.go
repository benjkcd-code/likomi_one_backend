package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidTeacherSyllabus = errors.New("le syllabus ou l'emploi du temps est invalide")
	pageRangePattern          = regexp.MustCompile(`(?i)^\s*(?:p(?:age)?\.?\s*)?(\d+)(?:\s*(?:-|–|—)\s*(?:p(?:age)?\.?\s*)?(\d+))?\s*$`)
	scheduleTimePattern       = regexp.MustCompile(`(?i)^\s*(\d{1,2})[h:](\d{2})?\s*[-–—]\s*(\d{1,2})[h:](\d{2})?\s*$`)
)

const (
	maxSyllabusChapters    = 100
	maxSyllabusAttachments = 100
	maxScheduleSlots       = 7
	maxSyllabusTitle       = 80
	maxSyllabusParts       = 50
	maxSyllabusPage        = 40
	maxSyllabusNote        = 2000
	maxScheduleTime        = 80
	maxScheduleRoom        = 100
)

type ClassSyllabusInput struct {
	Slots    []ClassScheduleSlotInput
	Chapters []SyllabusChapterInput
}

type ClassScheduleSlotInput struct {
	Day  string
	Time string
	Room string
}

type SyllabusChapterInput struct {
	Title                string
	Page                 string
	Note                 string
	Subtitles            []string
	CompletedSubtitles   []string
	CompletedSubtitlesOn map[string]string
	AttachmentIDs        []string
	CourseIDs            []string
	Weekday              *string
	ScheduledOn          *string
}

type ClassScheduleSlot struct {
	Weekday int16
	Time    string
	Room    string
}

type SyllabusChapter struct {
	Title                string
	Page                 string
	FirstPage            *int32
	LastPage             *int32
	Note                 string
	Subtitles            []string
	CompletedSubtitles   []string
	CompletedSubtitlesOn map[string]time.Time
	AttachmentIDs        []string
	CourseIDs            []string
	Weekday              *int16
	ScheduledOn          *time.Time
}

type NormalizedClassSyllabus struct {
	Slots    []ClassScheduleSlot
	Chapters []SyllabusChapter
}

type ClassSyllabusWriter interface {
	SaveClassSyllabus(
		context.Context,
		domaine.UserID,
		string,
		string,
		NormalizedClassSyllabus,
	) error
}

type SaveTeacherClassSyllabus struct {
	writer ClassSyllabusWriter
}

func NewSaveTeacherClassSyllabus(writer ClassSyllabusWriter) (*SaveTeacherClassSyllabus, error) {
	if writer == nil {
		return nil, errors.New("l'enregistreur de syllabus est requis")
	}
	return &SaveTeacherClassSyllabus{writer: writer}, nil
}

func (uc *SaveTeacherClassSyllabus) Execute(
	ctx context.Context,
	principal Principal,
	classID, subjectID string,
	input ClassSyllabusInput,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	classID = strings.TrimSpace(classID)
	subjectID = strings.TrimSpace(subjectID)
	if !uuidPattern.MatchString(classID) || !uuidPattern.MatchString(subjectID) {
		return ErrTeacherCourseNotFound
	}
	normalized, err := normaliserSyllabus(input)
	if err != nil {
		return err
	}
	return uc.writer.SaveClassSyllabus(
		ctx,
		principal.UserID(),
		classID,
		subjectID,
		normalized,
	)
}

func normaliserSyllabus(input ClassSyllabusInput) (NormalizedClassSyllabus, error) {
	if len(input.Slots) > maxScheduleSlots {
		return NormalizedClassSyllabus{}, invalidSyllabus("slots.count")
	}
	if len(input.Chapters) > maxSyllabusChapters {
		return NormalizedClassSyllabus{}, invalidSyllabus("chapters.count")
	}

	slots := make([]ClassScheduleSlot, 0, len(input.Slots))
	seenDays := make(map[int16]struct{}, len(input.Slots))
	for _, slot := range input.Slots {
		weekday, ok := syllabusWeekday(strings.ToLower(strings.TrimSpace(slot.Day)))
		if !ok {
			return NormalizedClassSyllabus{}, invalidSyllabus("slots.day")
		}
		if _, exists := seenDays[weekday]; exists {
			return NormalizedClassSyllabus{}, invalidSyllabus("slots.day.duplicate")
		}
		seenDays[weekday] = struct{}{}
		timeLabel := strings.TrimSpace(slot.Time)
		room := strings.TrimSpace(slot.Room)
		if len([]rune(timeLabel)) > maxScheduleTime || !validScheduleTime(timeLabel) {
			return NormalizedClassSyllabus{}, invalidSyllabus("slots.time")
		}
		if len([]rune(room)) > maxScheduleRoom {
			return NormalizedClassSyllabus{}, invalidSyllabus("slots.room")
		}
		slots = append(slots, ClassScheduleSlot{
			Weekday: weekday,
			Time:    timeLabel,
			Room:    room,
		})
	}

	chapters := make([]SyllabusChapter, 0, len(input.Chapters))
	for _, chapter := range input.Chapters {
		title := strings.TrimSpace(chapter.Title)
		page := strings.TrimSpace(chapter.Page)
		note := strings.TrimSpace(chapter.Note)
		if len([]rune(title)) < 2 || len([]rune(title)) > maxSyllabusTitle {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.title")
		}
		if len([]rune(page)) > maxSyllabusPage {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.page")
		}
		if len([]rune(note)) > maxSyllabusNote {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.note")
		}
		firstPage, lastPage, err := parseSyllabusPages(page)
		if err != nil {
			return NormalizedClassSyllabus{}, fmt.Errorf("%w: chapters.page", err)
		}
		if len(chapter.Subtitles) > maxSyllabusParts {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.subtitles.count")
		}
		subtitles := make([]string, 0, len(chapter.Subtitles))
		seenSubtitles := make(map[string]struct{}, len(chapter.Subtitles))
		for _, rawSubtitle := range chapter.Subtitles {
			subtitle := strings.TrimSpace(rawSubtitle)
			normalizedSubtitle := strings.ToLower(subtitle)
			if len([]rune(subtitle)) == 0 ||
				len([]rune(subtitle)) > maxSyllabusTitle {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.subtitles.value")
			}
			if _, duplicate := seenSubtitles[normalizedSubtitle]; duplicate {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.subtitles.duplicate")
			}
			seenSubtitles[normalizedSubtitle] = struct{}{}
			subtitles = append(subtitles, subtitle)
		}
		availableSubtitles := make(map[string]struct{}, len(subtitles))
		for _, subtitle := range subtitles {
			availableSubtitles[subtitle] = struct{}{}
		}
		completedSet := make(map[string]struct{}, len(chapter.CompletedSubtitles))
		for _, rawSubtitle := range chapter.CompletedSubtitles {
			subtitle := strings.TrimSpace(rawSubtitle)
			if _, exists := availableSubtitles[subtitle]; !exists {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.completed_subtitles")
			}
			if _, duplicate := completedSet[subtitle]; duplicate {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.completed_subtitles.duplicate")
			}
			completedSet[subtitle] = struct{}{}
		}
		completedSubtitlesOn := make(map[string]time.Time, len(chapter.CompletedSubtitlesOn))
		for rawSubtitle, rawDate := range chapter.CompletedSubtitlesOn {
			subtitle := strings.TrimSpace(rawSubtitle)
			if _, completed := completedSet[subtitle]; !completed {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.completed_subtitles_on.key")
			}
			completedOn, err := time.Parse("2006-01-02", strings.TrimSpace(rawDate))
			if err != nil {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.completed_subtitles_on.date")
			}
			completedSubtitlesOn[subtitle] = completedOn
		}
		completedSubtitles := make([]string, 0, len(completedSet))
		for _, subtitle := range subtitles {
			if _, completed := completedSet[subtitle]; completed {
				completedSubtitles = append(completedSubtitles, subtitle)
			}
		}
		attachmentIDs := make([]string, 0, len(chapter.AttachmentIDs))
		seenAttachments := make(map[string]struct{}, len(chapter.AttachmentIDs))
		if len(chapter.AttachmentIDs) > maxSyllabusAttachments {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.document_ids.count")
		}
		for _, rawID := range chapter.AttachmentIDs {
			id := strings.ToLower(strings.TrimSpace(rawID))
			if !uuidPattern.MatchString(id) {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.document_ids.value")
			}
			if _, duplicate := seenAttachments[id]; duplicate {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.document_ids.duplicate")
			}
			seenAttachments[id] = struct{}{}
			attachmentIDs = append(attachmentIDs, id)
		}
		courseIDs := make([]string, 0, len(chapter.CourseIDs))
		seenCourses := make(map[string]struct{}, len(chapter.CourseIDs))
		if len(chapter.CourseIDs) > maxSyllabusAttachments {
			return NormalizedClassSyllabus{}, invalidSyllabus("chapters.course_ids.count")
		}
		for _, rawID := range chapter.CourseIDs {
			id := strings.ToLower(strings.TrimSpace(rawID))
			if !uuidPattern.MatchString(id) {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.course_ids.value")
			}
			if _, duplicate := seenCourses[id]; duplicate {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.course_ids.duplicate")
			}
			seenCourses[id] = struct{}{}
			courseIDs = append(courseIDs, id)
		}
		var weekday *int16
		if chapter.Weekday != nil {
			normalizedDay := strings.ToLower(strings.TrimSpace(*chapter.Weekday))
			parsed, ok := syllabusWeekday(normalizedDay)
			if !ok {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.weekday")
			}
			weekday = &parsed
		}
		var scheduledOn *time.Time
		if chapter.ScheduledOn != nil {
			parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*chapter.ScheduledOn))
			if err != nil || weekday == nil {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.scheduled_on")
			}
			isoWeekday := int(parsed.Weekday())
			if isoWeekday == 0 {
				isoWeekday = 7
			}
			if int16(isoWeekday) != *weekday {
				return NormalizedClassSyllabus{}, invalidSyllabus("chapters.scheduled_on.weekday_mismatch")
			}
			scheduledOn = &parsed
		}
		chapters = append(chapters, SyllabusChapter{
			Title:                title,
			Page:                 page,
			FirstPage:            firstPage,
			LastPage:             lastPage,
			Note:                 note,
			Subtitles:            subtitles,
			CompletedSubtitles:   completedSubtitles,
			CompletedSubtitlesOn: completedSubtitlesOn,
			AttachmentIDs:        attachmentIDs,
			CourseIDs:            courseIDs,
			Weekday:              weekday,
			ScheduledOn:          scheduledOn,
		})
	}
	return NormalizedClassSyllabus{Slots: slots, Chapters: chapters}, nil
}

func invalidSyllabus(field string) error {
	return fmt.Errorf("%w: %s", ErrInvalidTeacherSyllabus, field)
}

func validScheduleTime(value string) bool {
	match := scheduleTimePattern.FindStringSubmatch(value)
	if match == nil {
		return false
	}

	startHour, err := strconv.Atoi(match[1])
	if err != nil {
		return false
	}
	startMinute, err := parseScheduleMinute(match[2])
	if err != nil {
		return false
	}
	endHour, err := strconv.Atoi(match[3])
	if err != nil {
		return false
	}
	endMinute, err := parseScheduleMinute(match[4])
	if err != nil {
		return false
	}
	if startHour > 23 || endHour > 23 || startMinute > 59 || endMinute > 59 {
		return false
	}
	return endHour*60+endMinute > startHour*60+startMinute
}

func parseScheduleMinute(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	return strconv.Atoi(value)
}

func syllabusWeekday(day string) (int16, bool) {
	switch day {
	case "monday", "lundi":
		return 1, true
	case "tuesday", "mardi":
		return 2, true
	case "wednesday", "mercredi":
		return 3, true
	case "thursday", "jeudi":
		return 4, true
	case "friday", "vendredi":
		return 5, true
	case "saturday", "samedi":
		return 6, true
	case "sunday", "dimanche":
		return 7, true
	default:
		return 0, false
	}
}

func parseSyllabusPages(page string) (*int32, *int32, error) {
	if page == "" {
		return nil, nil, nil
	}
	matches := pageRangePattern.FindStringSubmatch(page)
	if matches == nil {
		return nil, nil, ErrInvalidTeacherSyllabus
	}
	first, err := strconv.ParseInt(matches[1], 10, 32)
	if err != nil || first < 1 {
		return nil, nil, ErrInvalidTeacherSyllabus
	}
	last := first
	if matches[2] != "" {
		last, err = strconv.ParseInt(matches[2], 10, 32)
		if err != nil || last < first {
			return nil, nil, ErrInvalidTeacherSyllabus
		}
	}
	firstPage, lastPage := int32(first), int32(last)
	return &firstPage, &lastPage, nil
}
