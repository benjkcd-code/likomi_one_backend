package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentAccountCreator interface {
	Execute(ctx context.Context, registration application.StudentRegistration) (application.StudentAccount, error)
}

type studentAccountRequest struct {
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	Gender        string `json:"gender"`
	BirthDate     string `json:"birth_date"`
	TermsAccepted bool   `json:"terms_accepted"`
}

type studentAccountResponse struct {
	UserID      string    `json:"user_id"`
	Status      string    `json:"status"`
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
	// JoinToken autorise uniquement POST /classes/join. Il vaut 15 minutes et
	// est consommé dès le premier rattachement réussi. Il est absent quand le
	// rattachement n'est pas encore déployé sur l'environnement.
	JoinToken          string `json:"join_token,omitempty"`
	JoinTokenExpiresAt string `json:"join_token_expires_at,omitempty"`
}

func NewStudentAccountHandler(service studentAccountCreator, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de création de compte est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}

		r.Body = stdhttp.MaxBytesReader(w, r.Body, 8192)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var request studentAccountRequest
		if err := decoder.Decode(&request); err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}

		birthDate, err := time.Parse("2006-01-02", request.BirthDate)
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		account, err := service.Execute(r.Context(), application.StudentRegistration{
			FirstName:     request.FirstName,
			LastName:      request.LastName,
			Phone:         request.Phone,
			Email:         request.Email,
			Gender:        request.Gender,
			BirthDate:     birthDate,
			TermsAccepted: request.TermsAccepted,
		})
		if errors.Is(err, application.ErrInvalidStudentRegistration) {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if errors.Is(err, application.ErrAccountContactConflict) {
			writeAccountError(w, stdhttp.StatusConflict, "contact_unavailable")
			return
		}
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				logger.Error("création de compte indisponible",
					"sql_state", pgErr.Code,
					"constraint", pgErr.ConstraintName,
					"table", pgErr.TableName,
					"column", pgErr.ColumnName,
				)
			} else {
				logger.Error("création de compte indisponible", "error_type", fmt.Sprintf("%T", err))
			}
			writeAccountError(w, stdhttp.StatusInternalServerError, "account_creation_failed")
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusCreated)
		_ = json.NewEncoder(w).Encode(studentAccountResponse{
			UserID:             account.UserID.String(),
			Status:             "created",
			AccessToken:        account.AccessToken,
			TokenType:          "Bearer",
			ExpiresAt:          account.ExpiresAt.UTC(),
			JoinToken:          account.JoinToken,
			JoinTokenExpiresAt: account.JoinTokenExpiresAt.UTC().Format(time.RFC3339),
		})
	}, nil
}

func writeAccountError(w stdhttp.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
