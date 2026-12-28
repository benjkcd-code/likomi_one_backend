package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type classJoiner interface {
	Execute(context.Context, string, string) (application.ClassJoinResult, error)
	ExecuteForStudent(
		context.Context,
		application.Principal,
		string,
	) (application.ClassJoinResult, error)
}

type classJoinRequestLister interface {
	Execute(context.Context, application.Principal, string) ([]application.ClassJoinRequest, error)
}

type studentClassMembershipLister interface {
	Execute(context.Context, application.Principal) ([]application.StudentClassMembership, error)
}

type classJoinDecider interface {
	Execute(context.Context, application.Principal, string, string, string) error
}

type classSummaryResponse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Level      string `json:"level"`
	SchoolName string `json:"school_name"`
}

type classJoinResponse struct {
	Status      string                `json:"status"`
	Class       *classSummaryResponse `json:"class,omitempty"`
	AccessToken string                `json:"access_token,omitempty"`
	TokenType   string                `json:"token_type,omitempty"`
	ExpiresAt   *time.Time            `json:"expires_at,omitempty"`
}

type classJoinRequestResponse struct {
	StudentID   string    `json:"student_id"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	RequestedAt time.Time `json:"requested_at"`
}

type classJoinRequestsResponse struct {
	Requests []classJoinRequestResponse `json:"requests"`
}

type studentClassMembershipResponse struct {
	ClassID     string    `json:"class_id"`
	Status      string    `json:"status"`
	RequestedAt time.Time `json:"requested_at"`
}

type studentClassMembershipsResponse struct {
	Memberships []studentClassMembershipResponse `json:"memberships"`
}

// NewClassJoinHandler rattache l'élève à une classe avec un jeton de
// rattachement ou une session élève déjà authentifiée.
func NewClassJoinHandler(service classJoiner, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	return NewClassJoinHandlerWithSessions(service, nil, logger)
}

func NewClassJoinHandlerWithSessions(
	service classJoiner,
	sessions application.SessionAuthenticator,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de rattachement est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		token, ok := bearerCredential(r)
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}

		var request struct {
			Code string `json:"code"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		var (
			result application.ClassJoinResult
			err    error
		)
		if sessions == nil {
			result, err = service.Execute(r.Context(), token, request.Code)
		} else {
			principal, authErr := sessions.AuthenticateSession(r.Context(), token)
			switch {
			case authErr == nil && principal.IsAuthenticated():
				result, err = service.ExecuteForStudent(r.Context(), principal, request.Code)
			case errors.Is(authErr, application.ErrUnauthenticated):
				result, err = service.Execute(r.Context(), token, request.Code)
			case authErr != nil:
				logger.Error("validation de session pour le rattachement impossible",
					"error_type", errorType(authErr))
				writeAuthError(w, stdhttp.StatusServiceUnavailable, "authentication_unavailable")
				return
			default:
				writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
				return
			}
		}
		switch {
		case errors.Is(err, application.ErrJoinTokenInvalid):
			writeAuthError(w, stdhttp.StatusUnauthorized, "join_token_invalid")
			return
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case errors.Is(err, application.ErrClassCodeInvalid):
			writeAccountError(w, stdhttp.StatusUnprocessableEntity, "class_code_invalid")
			return
		case errors.Is(err, application.ErrClassCodeExpired):
			writeAccountError(w, stdhttp.StatusGone, "class_code_expired")
			return
		case errors.Is(err, application.ErrClassClosed):
			writeAccountError(w, stdhttp.StatusConflict, "class_closed")
			return
		case errors.Is(err, application.ErrClassFull):
			writeAccountError(w, stdhttp.StatusConflict, "class_full")
			return
		case err != nil:
			logger.Error("rattachement à une classe indisponible", "error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_join_failed")
			return
		}

		var expiresAt *time.Time
		tokenType := ""
		if result.AccessToken != "" {
			value := result.ExpiresAt.UTC()
			expiresAt = &value
			tokenType = "Bearer"
		}
		var class *classSummaryResponse
		if result.Status == application.ClassMembershipActive {
			class = &classSummaryResponse{
				ID:         result.Class.ID,
				Name:       result.Class.Name,
				Level:      result.Class.Level,
				SchoolName: result.Class.SchoolName,
			}
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, classJoinResponse{
			Status:      result.Status,
			AccessToken: result.AccessToken,
			TokenType:   tokenType,
			ExpiresAt:   expiresAt,
			Class:       class,
		})
	}, nil
}

// NewClassJoinRequestsHandler liste les demandes en attente d'une classe.
func NewClassJoinRequestsHandler(service classJoinRequestLister, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de lecture des demandes est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		requests, err := service.Execute(r.Context(), principal, chi.URLParam(r, "classId"))
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
			return
		case errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
			writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
			return
		case err != nil:
			logger.Error("lecture des demandes de rattachement indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "join_requests_unavailable")
			return
		}

		response := classJoinRequestsResponse{
			Requests: make([]classJoinRequestResponse, 0, len(requests)),
		}
		for _, demande := range requests {
			response.Requests = append(response.Requests, classJoinRequestResponse{
				StudentID:   demande.StudentID,
				FirstName:   demande.FirstName,
				LastName:    demande.LastName,
				RequestedAt: demande.RequestedAt,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

func NewStudentClassMembershipsHandler(
	service studentClassMembershipLister,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le lecteur des adhésions élève est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		memberships, err := service.Execute(r.Context(), principal)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case err != nil:
			logger.Error("lecture des adhésions élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "class_memberships_unavailable")
			return
		}

		response := studentClassMembershipsResponse{
			Memberships: make([]studentClassMembershipResponse, 0, len(memberships)),
		}
		for _, membership := range memberships {
			response.Memberships = append(response.Memberships, studentClassMembershipResponse{
				ClassID:     membership.ClassID,
				Status:      membership.Status,
				RequestedAt: membership.RequestedAt,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

// NewClassJoinDecisionHandler accepte ou refuse une demande de rattachement.
func NewClassJoinDecisionHandler(service classJoinDecider, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le cas d'usage de décision de rattachement est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		var request struct {
			Status string `json:"status"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}

		err := service.Execute(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			chi.URLParam(r, "studentId"),
			strings.TrimSpace(request.Status),
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrTeacherRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
			return
		case errors.Is(err, application.ErrJoinDecisionInvalid):
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		case errors.Is(err, application.ErrClassFull):
			writeAccountError(w, stdhttp.StatusConflict, "class_full")
			return
		case errors.Is(err, application.ErrTeacherCourseNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "class_not_found")
			return
		case errors.Is(err, application.ErrTeacherCourseClassNotAssigned):
			writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
			return
		case errors.Is(err, application.ErrJoinRequestNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "request_not_found")
			return
		case err != nil:
			logger.Error("enregistrement de la décision de rattachement impossible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "join_decision_failed")
			return
		}

		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}
