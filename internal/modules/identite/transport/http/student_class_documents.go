package http

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type studentClassDocumentsReader interface {
	StudentClassDocuments(
		context.Context,
		application.Principal,
		string,
	) ([]application.StudentClassDocument, error)
}

type studentClassDocumentLinker interface {
	StudentClassDocumentLink(
		context.Context,
		application.Principal,
		string,
		string,
	) (string, time.Time, error)
}

type studentClassDocumentsService interface {
	studentClassDocumentsReader
	studentClassDocumentLinker
}

type studentClassDocumentResponse struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Summary   string `json:"summary"`
	FileName  string `json:"file_name"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
}

func NewStudentClassDocumentsHandlers(
	service studentClassDocumentsService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, nil, errors.New("le service des documents de classe élève est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}
	list := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		documents, err := service.StudentClassDocuments(
			r.Context(),
			principal,
			chi.URLParam(r, "subjectId"),
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case errors.Is(err, application.ErrSacDocumentNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "subject_not_found")
			return
		case err != nil:
			logger.Error("lecture des documents partagés avec l'élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "documents_unavailable")
			return
		}
		response := make([]studentClassDocumentResponse, 0, len(documents))
		for _, document := range documents {
			response = append(response, studentClassDocumentResponse{
				ID:        document.ID,
				Title:     document.Title,
				Content:   document.Content,
				Summary:   document.Summary,
				FileName:  document.FileName,
				MimeType:  document.MimeType,
				SizeBytes: document.SizeBytes,
			})
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string]any{"documents": response})
	}
	link := func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		}
		url, _, err := service.StudentClassDocumentLink(
			r.Context(),
			principal,
			chi.URLParam(r, "subjectId"),
			chi.URLParam(r, "documentId"),
		)
		switch {
		case errors.Is(err, application.ErrUnauthenticated):
			writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
			return
		case errors.Is(err, application.ErrStudentRoleRequired):
			writeAccountError(w, stdhttp.StatusForbidden, "student_role_required")
			return
		case errors.Is(err, application.ErrSacDocumentNotFound):
			writeAccountError(w, stdhttp.StatusNotFound, "document_not_found")
			return
		case errors.Is(err, application.ErrSacStorageUnavailable):
			writeAccountError(w, stdhttp.StatusServiceUnavailable, "storage_unavailable")
			return
		case err != nil:
			logger.Error("lien du document de classe élève indisponible",
				"error_type", errorType(err))
			writeAccountError(w, stdhttp.StatusInternalServerError, "document_unavailable")
			return
		case strings.TrimSpace(url) == "":
			logger.Error("lien du document de classe élève vide")
			writeAccountError(w, stdhttp.StatusInternalServerError, "document_unavailable")
			return
		}
		stdhttp.Redirect(w, r, url, stdhttp.StatusTemporaryRedirect)
	}
	return list, link, nil
}
