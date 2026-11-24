package esmsafrica

import (
	"context"
	"errors"
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
)

type LoginCodeSender struct {
	provider sms.Provider
}

func NewLoginCodeSender(provider sms.Provider) (*LoginCodeSender, error) {
	if provider == nil {
		return nil, errors.New("le fournisseur SMS est requis")
	}
	return &LoginCodeSender{provider: provider}, nil
}

func (s *LoginCodeSender) Envoyer(ctx context.Context, contact, code string) error {
	if len(contact) == 0 || contact[0] != '+' {
		return errors.New("eSMS Africa accepte uniquement les numéros internationaux")
	}
	response, err := s.provider.Send(ctx, sms.Request{
		To:   contact,
		Text: fmt.Sprintf("Votre code Likomi One est %s. Il expire dans 5 minutes.", code),
	})
	if err != nil {
		return err
	}
	if response.ID == "" || (response.Status != "queued" && response.Status != "submitted") {
		return errors.New("eSMS Africa n'a pas accepté le SMS")
	}
	return nil
}
