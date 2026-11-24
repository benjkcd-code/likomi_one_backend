package esmsafrica

import (
	"context"
	"errors"
	"testing"

	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
)

type smsProviderStub struct {
	request  sms.Request
	response sms.Response
	err      error
}

func (s *smsProviderStub) Send(_ context.Context, request sms.Request) (sms.Response, error) {
	s.request = request
	return s.response, s.err
}

func TestLoginCodeSenderUsesAcceptedSMSStatus(t *testing.T) {
	provider := &smsProviderStub{response: sms.Response{ID: "test_123", Status: "queued"}}
	sender, err := NewLoginCodeSender(provider)
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Envoyer(context.Background(), "+242069611047", "482931"); err != nil {
		t.Fatalf("Envoyer() erreur inattendue: %v", err)
	}
	if provider.request.To != "+242069611047" || provider.request.Text == "" {
		t.Fatalf("requête SMS incomplète: %+v", provider.request)
	}
}

func TestLoginCodeSenderRejectsEmailAndProviderFailure(t *testing.T) {
	provider := &smsProviderStub{}
	sender, err := NewLoginCodeSender(provider)
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Envoyer(context.Background(), "personne@example.com", "482931"); err == nil {
		t.Fatal("l'adaptateur SMS ne doit pas traiter une adresse e-mail")
	}
	provider.err = errors.New("provider unavailable")
	if err := sender.Envoyer(context.Background(), "+242069611047", "482931"); err == nil {
		t.Fatal("l'erreur du fournisseur doit être propagée")
	}
}
