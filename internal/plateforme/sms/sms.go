package sms

import (
	"context"
	"fmt"
)

type Request struct {
	To     string
	Text   string
	Sender string
}

type Response struct {
	ID          string
	Status      string
	Environment string
	Livemode    *bool
}

type Provider interface {
	Send(context.Context, Request) (Response, error)
}

type ProviderError struct {
	StatusCode int
	Code       string
}

func (e *ProviderError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("le fournisseur SMS a refusé la requête (HTTP %d)", e.StatusCode)
	}
	return fmt.Sprintf("le fournisseur SMS a refusé la requête (HTTP %d, code %s)", e.StatusCode, e.Code)
}
