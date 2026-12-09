// Package famille délimite les relations parent-enfant et consentements.
package famille

import (
	"fmt"

	"github.com/amarie/likomi-one-backend/internal/commun/horloge"
	"github.com/amarie/likomi-one-backend/internal/modules/famille/application"
)

type Dependencies struct {
	Consents application.ConsentRepository
	Clock    horloge.Horloge
}

type Module struct {
	consents *application.ConsentService
}

func New(dependencies Dependencies) (*Module, error) {
	consents, err := application.NewConsentService(dependencies.Consents, dependencies.Clock)
	if err != nil {
		return nil, fmt.Errorf("composer le service des consentements: %w", err)
	}
	return &Module{consents: consents}, nil
}

func (m *Module) Consents() *application.ConsentService {
	return m.consents
}
