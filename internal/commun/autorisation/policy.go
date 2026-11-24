package autorisation

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

var (
	ErrDenied         = errors.New("autorisation refusée")
	ErrInvalidRequest = errors.New("requête d'autorisation invalide")
)

type Subject struct {
	ID    string
	Roles []string
}

type Resource struct {
	Type string
	ID   string
}

type Request struct {
	Subject  Subject
	Action   string
	Resource Resource
	Context  map[string]string
}

type Policy interface {
	Authorize(context.Context, Request) error
}

func Check(ctx context.Context, policy Policy, request Request) error {
	if ctx == nil {
		return ErrInvalidRequest
	}
	if policy == nil || isNilPolicy(policy) {
		return ErrDenied
	}
	if strings.TrimSpace(request.Subject.ID) == "" ||
		strings.TrimSpace(request.Action) == "" ||
		strings.TrimSpace(request.Resource.Type) == "" {
		return ErrInvalidRequest
	}

	request.Subject.Roles = append([]string(nil), request.Subject.Roles...)
	if request.Context != nil {
		values := make(map[string]string, len(request.Context))
		for key, value := range request.Context {
			values[key] = value
		}
		request.Context = values
	}
	if err := policy.Authorize(ctx, request); err != nil {
		if errors.Is(err, ErrDenied) {
			return ErrDenied
		}
		return fmt.Errorf("évaluer la politique d'autorisation: %w", err)
	}
	return nil
}

func isNilPolicy(policy Policy) bool {
	value := reflect.ValueOf(policy)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
