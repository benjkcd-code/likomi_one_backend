package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

var (
	ErrInvalidAdminCodeRequest  = errors.New("les paramètres du code sont invalides")
	ErrAdminSchoolNotFound      = errors.New("l'établissement est introuvable")
	ErrAdminTeacherNotFound     = errors.New("le professeur est introuvable")
	ErrAdminTeacherRoleRequired = errors.New("le compte n'a pas le rôle professeur")
)

const (
	defaultRegistrationCodeDays = 90
	defaultLoginCodeDays        = 30
	maxAdminCodeDays            = 365
)

// AdminSchool est un établissement sélectionnable dans l'interface admin.
type AdminSchool struct {
	ID   string
	Name string
}

// AdminTeacher est un professeur existant, listé dans l'interface admin.
type AdminTeacher struct {
	ID        string
	FirstName string
	LastName  string
	Phone     string
	Email     string
	CreatedAt time.Time
}

// AdminGeneratedCode porte le code en clair, renvoyé une seule fois.
type AdminGeneratedCode struct {
	Code      string
	ExpiresAt time.Time
	School    *AdminSchool
	Teacher   *AdminTeacher
}

// AdminCatalogReader alimente les listes déroulantes de l'interface admin.
type AdminCatalogReader interface {
	ListSchools(context.Context) ([]AdminSchool, error)
	FindSchool(context.Context, string) (AdminSchool, error)
	ListTeachers(context.Context) ([]AdminTeacher, error)
}

// AdminTeacherRegistrationCodeWriter enregistre un code d'inscription.
type AdminTeacherRegistrationCodeWriter interface {
	CreateTeacherRegistrationCode(context.Context, string, string, time.Time) error
}

// ListAdminSchools renvoie les établissements disponibles.
type ListAdminSchools struct {
	reader AdminCatalogReader
}

func NewListAdminSchools(reader AdminCatalogReader) (*ListAdminSchools, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du catalogue admin est requis")
	}
	return &ListAdminSchools{reader: reader}, nil
}

func (uc *ListAdminSchools) Execute(ctx context.Context) ([]AdminSchool, error) {
	schools, err := uc.reader.ListSchools(ctx)
	if err != nil {
		return nil, err
	}
	if schools == nil {
		schools = []AdminSchool{}
	}
	return schools, nil
}

// ListAdminTeachers renvoie les comptes ayant le rôle professeur.
type ListAdminTeachers struct {
	reader AdminCatalogReader
}

func NewListAdminTeachers(reader AdminCatalogReader) (*ListAdminTeachers, error) {
	if reader == nil {
		return nil, errors.New("le lecteur du catalogue admin est requis")
	}
	return &ListAdminTeachers{reader: reader}, nil
}

func (uc *ListAdminTeachers) Execute(ctx context.Context) ([]AdminTeacher, error) {
	teachers, err := uc.reader.ListTeachers(ctx)
	if err != nil {
		return nil, err
	}
	if teachers == nil {
		teachers = []AdminTeacher{}
	}
	return teachers, nil
}

// GenerateTeacherRegistrationCode émet un code d'inscription pour un établissement.
type GenerateTeacherRegistrationCode struct {
	catalog AdminCatalogReader
	writer  AdminTeacherRegistrationCodeWriter
	clock   horloge.Horloge
}

func NewGenerateTeacherRegistrationCode(
	catalog AdminCatalogReader,
	writer AdminTeacherRegistrationCodeWriter,
	clock horloge.Horloge,
) (*GenerateTeacherRegistrationCode, error) {
	if catalog == nil || writer == nil {
		return nil, errors.New("le repository admin est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge est requise")
	}
	return &GenerateTeacherRegistrationCode{catalog: catalog, writer: writer, clock: clock}, nil
}

func (uc *GenerateTeacherRegistrationCode) Execute(
	ctx context.Context,
	schoolID string,
	validForDays int,
) (AdminGeneratedCode, error) {
	schoolID = strings.TrimSpace(schoolID)
	if !uuidPattern.MatchString(schoolID) {
		return AdminGeneratedCode{}, ErrInvalidAdminCodeRequest
	}
	duration, err := dureeCode(validForDays, defaultRegistrationCodeDays)
	if err != nil {
		return AdminGeneratedCode{}, err
	}

	school, err := uc.catalog.FindSchool(ctx, schoolID)
	if errors.Is(err, ErrAdminSchoolNotFound) {
		return AdminGeneratedCode{}, ErrAdminSchoolNotFound
	}
	if err != nil {
		return AdminGeneratedCode{}, err
	}

	code, hash, err := domaine.GenerateTeacherCode()
	if err != nil {
		return AdminGeneratedCode{}, err
	}
	expires := uc.clock.Maintenant().UTC().Add(duration)
	if err := uc.writer.CreateTeacherRegistrationCode(ctx, hash, schoolID, expires); err != nil {
		return AdminGeneratedCode{}, err
	}
	return AdminGeneratedCode{Code: code, ExpiresAt: expires, School: &school}, nil
}

// GenerateTeacherLoginCode émet un code de reconnexion pour un professeur existant.
type GenerateTeacherLoginCode struct {
	users  LoginRepository
	writer TeacherLoginCodeWriter
	clock  horloge.Horloge
}

func NewGenerateTeacherLoginCode(
	users LoginRepository,
	writer TeacherLoginCodeWriter,
	clock horloge.Horloge,
) (*GenerateTeacherLoginCode, error) {
	if users == nil || writer == nil {
		return nil, errors.New("le repository admin est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge est requise")
	}
	return &GenerateTeacherLoginCode{users: users, writer: writer, clock: clock}, nil
}

func (uc *GenerateTeacherLoginCode) Execute(
	ctx context.Context,
	contact string,
	userID string,
	validForDays int,
) (AdminGeneratedCode, error) {
	duration, err := dureeCode(validForDays, defaultLoginCodeDays)
	if err != nil {
		return AdminGeneratedCode{}, err
	}

	user, err := uc.trouverProfesseur(ctx, contact, userID)
	if err != nil {
		return AdminGeneratedCode{}, err
	}

	code, hash, err := domaine.GenerateTeacherCode()
	if err != nil {
		return AdminGeneratedCode{}, err
	}
	expires := uc.clock.Maintenant().UTC().Add(duration)
	if err := uc.writer.CreateTeacherLoginCode(ctx, user.ID, hash, expires); err != nil {
		return AdminGeneratedCode{}, err
	}
	return AdminGeneratedCode{
		Code:      code,
		ExpiresAt: expires,
		Teacher: &AdminTeacher{
			ID:        user.ID,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Phone:     user.Phone,
			Email:     user.Email,
		},
	}, nil
}

func (uc *GenerateTeacherLoginCode) trouverProfesseur(
	ctx context.Context,
	contact string,
	userID string,
) (LoginUser, error) {
	userID = strings.TrimSpace(userID)
	var (
		user LoginUser
		err  error
	)
	if userID != "" {
		if !uuidPattern.MatchString(userID) {
			return LoginUser{}, ErrAdminTeacherNotFound
		}
		user, err = uc.users.FindLoginUserByID(ctx, userID)
	} else {
		normalized, normalizeErr := normaliserContactAdmin(contact)
		if normalizeErr != nil {
			return LoginUser{}, normalizeErr
		}
		user, err = uc.users.FindLoginUser(ctx, normalized)
	}
	if errors.Is(err, domaine.ErrUserNotFound) {
		return LoginUser{}, ErrAdminTeacherNotFound
	}
	if err != nil {
		return LoginUser{}, err
	}
	for _, role := range user.Roles {
		if role == domaine.RoleTeacher.String() {
			return user, nil
		}
	}
	return LoginUser{}, ErrAdminTeacherRoleRequired
}

func dureeCode(validForDays, fallback int) (time.Duration, error) {
	if validForDays == 0 {
		validForDays = fallback
	}
	if validForDays < 1 || validForDays > maxAdminCodeDays {
		return 0, ErrInvalidAdminCodeRequest
	}
	return time.Duration(validForDays) * 24 * time.Hour, nil
}

// normaliserContactAdmin ramène un numéro ou un mail au format stocké en base.
func normaliserContactAdmin(contact string) (string, error) {
	contact = strings.TrimSpace(contact)
	if contact == "" {
		return "", ErrInvalidAdminCodeRequest
	}
	if strings.Contains(contact, "@") {
		return strings.ToLower(contact), nil
	}
	digits := strings.NewReplacer(
		" ", "", "-", "", ".", "", "(", "", ")", "",
	).Replace(contact)
	switch {
	case strings.HasPrefix(digits, "+242"):
	case strings.HasPrefix(digits, "242"):
		digits = "+" + digits
	case len(digits) == 9:
		digits = "+242" + digits
	}
	if len(digits) != 13 {
		return "", ErrInvalidAdminCodeRequest
	}
	return digits, nil
}
