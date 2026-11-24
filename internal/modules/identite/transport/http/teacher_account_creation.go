package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type teacherAccountCreator interface {
	Execute(ctx context.Context, registration application.TeacherRegistration) (application.TeacherAccount, error)
}

type teacherAccountRequest struct {
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	BirthDate     string `json:"birth_date"`
	TermsAccepted bool   `json:"terms_accepted"`
	TeacherCode   string `json:"teacher_code"`
}

type teacherAccountResponse struct {
	UserID      string    `json:"user_id"`
	SchoolID    string    `json:"school_id"`
	SchoolName  string    `json:"school_name"`
	Status      string    `json:"status"`
	Role        string    `json:"role"`
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func NewTeacherAccountHandler(service teacherAccountCreator, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de création de compte professeur est requis")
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
		var request teacherAccountRequest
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
		account, err := service.Execute(r.Context(), application.TeacherRegistration{
			StudentRegistration: application.StudentRegistration{
				FirstName:     request.FirstName,
				LastName:      request.LastName,
				Phone:         request.Phone,
				Email:         request.Email,
				BirthDate:     birthDate,
				TermsAccepted: request.TermsAccepted,
			},
			TeacherCode: request.TeacherCode,
		})
		if errors.Is(err, application.ErrInvalidStudentRegistration) {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if errors.Is(err, application.ErrInvalidTeacherCode) {
			writeAccountError(w, stdhttp.StatusUnprocessableEntity, "teacher_code_invalid")
			return
		}
		if errors.Is(err, application.ErrAccountContactConflict) {
			writeAccountError(w, stdhttp.StatusConflict, "contact_unavailable")
			return
		}
		if err != nil {
			logAccountCreationError(logger, err)
			writeAccountError(w, stdhttp.StatusInternalServerError, "account_creation_failed")
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(stdhttp.StatusCreated)
		_ = json.NewEncoder(w).Encode(teacherAccountResponse{
			UserID:      account.UserID.String(),
			SchoolID:    account.SchoolID,
			SchoolName:  account.SchoolName,
			Status:      "created",
			Role:        "teacher",
			AccessToken: account.AccessToken,
			TokenType:   "Bearer",
			ExpiresAt:   account.ExpiresAt,
		})
	}, nil
}

func logAccountCreationError(logger *slog.Logger, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		logger.Error("création de compte indisponible",
			"sql_state", pgErr.Code,
			"constraint", pgErr.ConstraintName,
			"table", pgErr.TableName,
			"column", pgErr.ColumnName,
		)
		return
	}
	logger.Error("création de compte indisponible", "error_type", errorType(err))
}
