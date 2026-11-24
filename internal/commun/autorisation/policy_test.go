package autorisation

import (
	"context"
	"errors"
	"testing"
)

type policyFunc func(context.Context, Request) error

func (f policyFunc) Authorize(ctx context.Context, request Request) error {
	return f(ctx, request)
}

func TestCheckDelegatesExplicitDecisionAndRequestContext(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "request-context")
	called := false
	policy := policyFunc(func(received context.Context, request Request) error {
		called = true
		if received.Value(contextKey{}) != "request-context" {
			t.Fatal("le contexte d'opération doit être transmis")
		}
		if request.Subject.ID != "user-1" || request.Action != "profile.read" ||
			request.Resource.Type != "user-profile" || request.Resource.ID != "user-2" {
			t.Fatalf("requête d'autorisation inattendue: %+v", request)
		}
		if len(request.Subject.Roles) != 1 || request.Subject.Roles[0] != "parent" {
			t.Fatalf("rôles absents de la requête: %v", request.Subject.Roles)
		}
		if request.Context["school_id"] != "school-1" {
			t.Fatalf("contexte de ressource absent: %v", request.Context)
		}
		return nil
	})

	request := Request{
		Subject:  Subject{ID: "user-1", Roles: []string{"parent"}},
		Action:   "profile.read",
		Resource: Resource{Type: "user-profile", ID: "user-2"},
		Context:  map[string]string{"school_id": "school-1"},
	}
	if err := Check(ctx, policy, request); err != nil {
		t.Fatalf("Check() erreur inattendue: %v", err)
	}
	if !called {
		t.Fatal("la politique explicite doit être appelée")
	}
}

func TestCheckFailsClosedWithoutPolicy(t *testing.T) {
	if err := Check(context.Background(), nil, validRequest()); !errors.Is(err, ErrDenied) {
		t.Fatalf("erreur = %v, attendu ErrDenied", err)
	}
	var typedNil *policyFunc
	if err := Check(context.Background(), typedNil, validRequest()); !errors.Is(err, ErrDenied) {
		t.Fatalf("politique typed-nil: erreur = %v, attendu ErrDenied", err)
	}
	if err := Check(nil, policyFunc(func(context.Context, Request) error { return nil }), validRequest()); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("contexte nil: erreur = %v, attendu ErrInvalidRequest", err)
	}
}

func TestCheckRejectsIncompleteRequestBeforePolicy(t *testing.T) {
	called := false
	policy := policyFunc(func(context.Context, Request) error {
		called = true
		return nil
	})

	if err := Check(context.Background(), policy, Request{}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("erreur = %v, attendu ErrInvalidRequest", err)
	}
	if called {
		t.Fatal("une requête incomplète ne doit pas parvenir à la politique")
	}
}

func TestCheckKeepsDeniedAndOperationalErrorsDistinct(t *testing.T) {
	operationalFailure := errors.New("policy store unavailable")
	for _, test := range []struct {
		name string
		err  error
		want error
	}{
		{name: "refus", err: ErrDenied, want: ErrDenied},
		{name: "erreur technique", err: operationalFailure, want: operationalFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Check(context.Background(), policyFunc(func(context.Context, Request) error {
				return test.err
			}), validRequest())
			if !errors.Is(err, test.want) {
				t.Fatalf("erreur = %v, attendu errors.Is(_, %v)", err, test.want)
			}
		})
	}
}

func TestCheckCopiesMutablePolicyInputs(t *testing.T) {
	roles := []string{"parent"}
	values := map[string]string{"school_id": "school-1"}
	policy := policyFunc(func(_ context.Context, request Request) error {
		request.Subject.Roles[0] = "teacher"
		request.Context["school_id"] = "school-2"
		return nil
	})
	request := validRequest()
	request.Subject.Roles = roles
	request.Context = values

	if err := Check(context.Background(), policy, request); err != nil {
		t.Fatalf("Check() erreur inattendue: %v", err)
	}
	if roles[0] != "parent" || values["school_id"] != "school-1" {
		t.Fatal("la politique ne doit pas pouvoir modifier les données détenues par l'appelant")
	}
}

func validRequest() Request {
	return Request{
		Subject:  Subject{ID: "user-1"},
		Action:   "resource.read",
		Resource: Resource{Type: "resource", ID: "resource-1"},
	}
}
