package application

import (
	"context"
	"fmt"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
)

type Profile struct {
	UserID        domaine.UserID
	FirstName     string
	LastName      string
	ProfileFileID *string
}

type ProfileService interface {
	Consulter(ctx context.Context, principal Principal, targetID string) (Profile, error)
}

type GetProfile struct {
	reader     ProfileReader
	authorizer ProfileAccessAuthorizer
}

func NewGetProfile(reader ProfileReader, authorizer ProfileAccessAuthorizer) (*GetProfile, error) {
	if reader == nil {
		return nil, fmt.Errorf("le lecteur de profils est requis")
	}
	if authorizer == nil {
		return nil, fmt.Errorf("l'autorisation de lecture des profils est requise")
	}
	return &GetProfile{reader: reader, authorizer: authorizer}, nil
}

func (uc *GetProfile) Consulter(ctx context.Context, principal Principal, targetValue string) (Profile, error) {
	if !principal.IsAuthenticated() {
		return Profile{}, ErrUnauthenticated
	}
	targetID, err := domaine.ParseUserID(targetValue)
	if err != nil {
		return Profile{}, err
	}
	if err := uc.authorizer.AuthorizeProfileRead(ctx, principal, targetID); err != nil {
		return Profile{}, err
	}

	user, err := uc.reader.ReadProfile(ctx, targetID)
	if err != nil {
		return Profile{}, err
	}
	if user.ID != targetID {
		return Profile{}, domaine.ErrProfileIdentityMismatch
	}

	return Profile{
		UserID:        user.ID,
		FirstName:     user.FirstName,
		LastName:      user.LastName,
		ProfileFileID: user.ProfileFileID,
	}, nil
}
