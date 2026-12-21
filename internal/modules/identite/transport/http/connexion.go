package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type loginCodeRequester interface {
	Execute(context.Context, string) error
}

type teacherCodeVerifier interface {
	Execute(context.Context, string, string) (application.LoginResult, error)
}

type loginVerifier interface {
	Execute(context.Context, string, string) (application.LoginResult, error)
}

type loginCodeRequest struct {
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
}

type loginCodeResponse struct {
	Sent           bool   `json:"sent"`
	Status         string `json:"status"`
	ExpiresIn      int    `json:"expires_in"`
	DeliveryStatus string `json:"delivery_status"`
}

type loginRequest struct {
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
	Code    string `json:"code"`
}

type loginUserResponse struct {
	ID        string   `json:"id"`
	FirstName string   `json:"first_name"`
	LastName  string   `json:"last_name"`
	Phone     string   `json:"phone"`
	Email     string   `json:"email"`
	BirthDate string   `json:"birth_date"`
	Roles     []string `json:"roles"`
}

type loginSchoolResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type loginResponse struct {
	AccessToken string               `json:"access_token"`
	TokenType   string               `json:"token_type"`
	ExpiresAt   time.Time            `json:"expires_at"`
	User        loginUserResponse    `json:"user"`
	School      *loginSchoolResponse `json:"school,omitempty"`
}

func NewLoginCodeHandler(service loginCodeRequester, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de code de connexion est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request loginCodeRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		contact, valid := contactFromRequest(request.Contact, request.Phone)
		if !valid {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		err := service.Execute(r.Context(), contact)
		switch {
		case errors.Is(err, application.ErrInvalidLoginContact):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrLoginCodeDelivery):
			writeAccountError(w, stdhttp.StatusServiceUnavailable, "login_code_unavailable")
			return
		case errors.Is(err, application.ErrLoginCodeRateLimited):
			writeAccountError(w, stdhttp.StatusTooManyRequests, "otp_rate_limited")
			return
		case err != nil:
			logger.Error("envoi du code de connexion indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "login_code_failed")
			return
		}

		writeTeacherJSON(w, stdhttp.StatusAccepted, loginCodeResponse{
			Sent:           true,
			Status:         "accepted",
			ExpiresIn:      300,
			DeliveryStatus: "not_confirmed",
		})
	}, nil
}

func writeLoginResponse(w stdhttp.ResponseWriter, result application.LoginResult) {
	response := loginResponse{
		AccessToken: result.AccessToken,
		TokenType:   "Bearer",
		ExpiresAt:   result.ExpiresAt.UTC(),
		User: loginUserResponse{
			ID:        result.User.ID,
			FirstName: result.User.FirstName,
			LastName:  result.User.LastName,
			Phone:     result.User.Phone,
			Email:     result.User.Email,
			BirthDate: result.User.BirthDate,
			Roles:     result.User.Roles,
		},
	}
	if result.User.SchoolID != "" {
		response.School = &loginSchoolResponse{
			ID:   result.User.SchoolID,
			Name: result.User.SchoolName,
		}
	}
	writeTeacherJSON(w, stdhttp.StatusCreated, response)
}

// NewTeacherCodeLoginHandler ouvre une session avec le code permanent
// remis par l'administrateur. Aucun SMS n'est envoyé.
func NewTeacherCodeLoginHandler(
	service teacherCodeVerifier,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de connexion professeur est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request struct {
			Contact string `json:"contact"`
			Code    string `json:"code"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		result, err := service.Execute(r.Context(), request.Contact, request.Code)
		switch {
		case errors.Is(err, application.ErrTeacherContactNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "teacher_contact_not_found")
			return
		case errors.Is(err, application.ErrInvalidLoginCode),
			errors.Is(err, application.ErrLoginCodeNotFound),
			errors.Is(err, application.ErrLoginCodeExpired):
			writeAccountError(w, stdhttp.StatusUnauthorized, "invalid_teacher_code")
			return
		case errors.Is(err, application.ErrInvalidLoginContact):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case err != nil:
			logger.Error("connexion professeur indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "login_failed")
			return
		}
		writeLoginResponse(w, result)
	}, nil
}

func NewLoginHandler(service loginVerifier, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de connexion est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		var request loginRequest
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		contact, valid := contactFromRequest(request.Contact, request.Phone)
		if !valid {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		result, err := service.Execute(r.Context(), contact, request.Code)
		switch {
		case errors.Is(err, application.ErrInvalidLoginContact):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrLoginCodeDelivery):
			writeAccountError(w, stdhttp.StatusServiceUnavailable, "login_code_unavailable")
			return
		case errors.Is(err, application.ErrLoginCodeExpired):
			writeAccountError(w, stdhttp.StatusGone, "code_expired")
			return
		case errors.Is(err, application.ErrLoginCodeTooManyTries):
			writeAccountError(w, stdhttp.StatusTooManyRequests, "too_many_attempts")
			return
		case errors.Is(err, application.ErrLoginCodeNotFound),
			errors.Is(err, application.ErrInvalidLoginCode):
			writeAccountError(w, stdhttp.StatusUnauthorized, "invalid_code")
			return
		case err != nil:
			logger.Error("connexion indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "login_failed")
			return
		}

		writeLoginResponse(w, result)
	}, nil
}

func contactFromRequest(contact, phone string) (string, bool) {
	if contact != "" && phone != "" && strings.TrimSpace(contact) != strings.TrimSpace(phone) {
		return "", false
	}
	if contact != "" {
		return contact, true
	}
	if phone != "" {
		return phone, true
	}
	return "", false
}
