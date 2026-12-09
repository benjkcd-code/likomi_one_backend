package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

// TeacherLoginCodeWriter enregistre un code de reconnexion remis par l'admin.
type TeacherLoginCodeWriter interface {
	CreateTeacherLoginCode(context.Context, string, string) error
}

// VerifyTeacherLoginCode ouvre une session professeur avec le code remis par
// l'administrateur, sans SMS ni mot de passe.
//
// Le code fait 8 caractères, comme le code d'inscription : il est lisible au
// téléphone et se recopie sans ambiguïté. Il est permanent et réutilisable.
type VerifyTeacherLoginCode struct {
	repository LoginRepository
	clock      horloge.Horloge
}

func NewVerifyTeacherLoginCode(
	repository LoginRepository,
	clock horloge.Horloge,
) (*VerifyTeacherLoginCode, error) {
	if repository == nil {
		return nil, errors.New("le repository de connexion est requis")
	}
	if clock == nil {
		return nil, errors.New("l'horloge est requise")
	}
	return &VerifyTeacherLoginCode{repository: repository, clock: clock}, nil
}

func (uc *VerifyTeacherLoginCode) Execute(
	ctx context.Context,
	contact string,
	code string,
) (LoginResult, error) {
	normalizedContact, err := normaliserContact(contact)
	if err != nil {
		return LoginResult{}, ErrInvalidLoginContact
	}
	normalized, err := domaine.NormalizeTeacherCode(code)
	if err != nil {
		return LoginResult{}, ErrInvalidLoginCode
	}
	hash, err := domaine.HashTeacherCode(normalized)
	if err != nil {
		return LoginResult{}, ErrInvalidLoginCode
	}

	userID, err := uc.repository.ConsumeTeacherLoginCode(ctx, hash)
	if errors.Is(err, ErrLoginCodeNotFound) {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	if err != nil {
		return LoginResult{}, err
	}

	user, err := uc.repository.FindLoginUserByID(ctx, userID)
	if errors.Is(err, domaine.ErrUserNotFound) {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	if err != nil {
		return LoginResult{}, err
	}
	if !teacherContactMatches(user, normalizedContact) {
		return LoginResult{}, ErrLoginCodeNotFound
	}
	estProfesseur := false
	for _, role := range user.Roles {
		if role == domaine.RoleTeacher.String() {
			estProfesseur = true
			break
		}
	}
	if !estProfesseur {
		return LoginResult{}, ErrTeacherRoleRequired
	}

	accessToken, tokenHash, err := nouveauJetonSession()
	if err != nil {
		return LoginResult{}, fmt.Errorf("générer le jeton de session: %w", err)
	}
	now := uc.clock.Maintenant().UTC()
	expires := now.Add(loginSessionLifetime)
	created, err := uc.repository.CreateLoginSession(
		ctx,
		domaine.UserID(user.ID),
		tokenHash,
		expires,
	)
	if err != nil {
		return LoginResult{}, err
	}
	if !created.IsZero() {
		expires = created
	}
	return LoginResult{AccessToken: accessToken, ExpiresAt: expires, User: user}, nil
}

func teacherContactMatches(user LoginUser, contact string) bool {
	for _, candidate := range []string{user.Phone, user.Email} {
		normalized, err := normaliserContact(candidate)
		if err == nil && normalized == contact {
			return true
		}
	}
	return false
}
