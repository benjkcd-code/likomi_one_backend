package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const (
	maxCourseSourceMultipartMemory = 8 << 20
	maxCourseSourceUpdateBody      = 2 << 20
)

type courseSourceService interface {
	Extraire(context.Context, application.Principal, application.CourseSourceInput) (application.CourseSource, error)
	Relancer(context.Context, application.Principal, string) (application.CourseSource, error)
	Lister(context.Context, application.Principal, string) ([]application.CourseSource, error)
	Lire(context.Context, application.Principal, string) (application.CourseSource, error)
	Modifier(context.Context, application.Principal, string, application.CourseSourceModification) (application.CourseSource, error)
	Supprimer(context.Context, application.Principal, string) error
	LienFichier(context.Context, application.Principal, string) (string, time.Time, error)
	TailleMaxUpload() int64
}

type courseSourceImageResponse struct {
	ID           string  `json:"id"`
	TopLeftX     float64 `json:"top_left_x"`
	TopLeftY     float64 `json:"top_left_y"`
	BottomRightX float64 `json:"bottom_right_x"`
	BottomRightY float64 `json:"bottom_right_y"`
	Conservee    bool    `json:"stored"`
}

type courseSourceBlockResponse struct {
	Type         string  `json:"type"`
	Content      string  `json:"content"`
	TopLeftX     float64 `json:"top_left_x,omitempty"`
	TopLeftY     float64 `json:"top_left_y,omitempty"`
	BottomRightX float64 `json:"bottom_right_x,omitempty"`
	BottomRightY float64 `json:"bottom_right_y,omitempty"`
}

type courseSourcePageResponse struct {
	Index  int                             `json:"index"`
	Text   string                          `json:"text"`
	Header string                          `json:"header,omitempty"`
	Footer string                          `json:"footer,omitempty"`
	Tables []application.CourseSourceTable `json:"tables,omitempty"`
	Images []courseSourceImageResponse     `json:"images,omitempty"`
	Blocks []courseSourceBlockResponse     `json:"blocks,omitempty"`
}

type courseSourceResponse struct {
	ID          string                     `json:"id"`
	CourseID    string                     `json:"course_id,omitempty"`
	SourceType  string                     `json:"source_type"`
	Status      string                     `json:"status"`
	FileName    string                     `json:"file_name"`
	MimeType    string                     `json:"mime_type"`
	SizeBytes   int64                      `json:"size_bytes"`
	PageCount   int                        `json:"page_count"`
	Text        string                     `json:"text"`
	Pages       []courseSourcePageResponse `json:"pages"`
	Model       string                     `json:"model"`
	Validated   bool                       `json:"validated"`
	FailureCode string                     `json:"failure_code,omitempty"`
	CreatedAt   time.Time                  `json:"created_at"`
}

type courseSourcesResponse struct {
	Sources []courseSourceResponse `json:"sources"`
}

type courseSourceUpdateRequest struct {
	Text      *string                      `json:"text"`
	Pages     []courseSourcePageCorrection `json:"pages"`
	Validated *bool                        `json:"validated"`
	CourseID  *string                      `json:"course_id"`
}

type courseSourcePageCorrection struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// NewCourseSourceCreateHandler importe un PDF ou une image et lance l'OCR.
func NewCourseSourceCreateHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "multipart/form-data" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}

		limite := service.TailleMaxUpload()
		r.Body = stdhttp.MaxBytesReader(w, r.Body, limite+(1<<20))
		if err := r.ParseMultipartForm(maxCourseSourceMultipartMemory); err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()

		file, header, err := r.FormFile("file")
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		defer file.Close()

		contenu, err := io.ReadAll(io.LimitReader(file, limite+1))
		if err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if int64(len(contenu)) > limite {
			writeAccountError(w, stdhttp.StatusRequestEntityTooLarge, "file_too_large")
			return
		}

		nom := r.FormValue("file_name")
		if strings.TrimSpace(nom) == "" {
			nom = header.Filename
		}
		source, err := service.Extraire(r.Context(), principal, application.CourseSourceInput{
			FileName: nom,
			CourseID: r.FormValue("course_id"),
			Contenu:  contenu,
		})
		if !handler.reply(w, err, "import de la source impossible", "source_import_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, courseSourceResponseFrom(source))
	}, nil
}

// NewCourseSourceRetryHandler relance l'extraction d'une source déjà stockée.
func NewCourseSourceRetryHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		source, err := service.Relancer(r.Context(), principal, chi.URLParam(r, "sourceId"))
		if !handler.reply(w, err, "relance de l'extraction impossible", "source_extract_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, courseSourceResponseFrom(source))
	}, nil
}

// NewCourseSourceListHandler liste les sources du professeur.
func NewCourseSourceListHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		sources, err := service.Lister(r.Context(), principal, r.URL.Query().Get("course_id"))
		if !handler.reply(w, err, "lecture des sources impossible", "source_read_failed") {
			return
		}
		response := courseSourcesResponse{
			Sources: make([]courseSourceResponse, 0, len(sources)),
		}
		for _, source := range sources {
			response.Sources = append(response.Sources, courseSourceResponseFrom(source))
		}
		writeTeacherJSON(w, stdhttp.StatusOK, response)
	}, nil
}

// NewCourseSourceReadHandler lit une source du professeur.
func NewCourseSourceReadHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		source, err := service.Lire(r.Context(), principal, chi.URLParam(r, "sourceId"))
		if !handler.reply(w, err, "lecture de la source impossible", "source_read_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, courseSourceResponseFrom(source))
	}, nil
}

// NewCourseSourceUpdateHandler enregistre les corrections et la validation.
func NewCourseSourceUpdateHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}

		var request courseSourceUpdateRequest
		if !decodeCourseSourceBody(w, r, &request) {
			return
		}
		if request.Text == nil && len(request.Pages) == 0 &&
			request.Validated == nil && request.CourseID == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		modification := application.CourseSourceModification{
			Texte:    request.Text,
			CourseID: request.CourseID,
		}
		if request.Validated != nil {
			modification.Valider = *request.Validated
		}
		for _, page := range request.Pages {
			modification.Pages = append(modification.Pages, application.CourseSourcePage{
				Index: page.Index,
				Text:  page.Text,
			})
		}

		source, err := service.Modifier(
			r.Context(),
			principal,
			chi.URLParam(r, "sourceId"),
			modification,
		)
		if !handler.reply(w, err, "mise à jour de la source impossible", "source_update_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, courseSourceResponseFrom(source))
	}, nil
}

// NewCourseSourceDeleteHandler supprime une source et son fichier.
func NewCourseSourceDeleteHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		err := service.Supprimer(r.Context(), principal, chi.URLParam(r, "sourceId"))
		if !handler.reply(w, err, "suppression de la source impossible", "source_delete_failed") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}

// NewCourseSourceFileHandler renvoie un lien signé vers le fichier original.
func NewCourseSourceFileHandler(service courseSourceService, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newCourseSourceHandler(service, logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		lien, expire, err := service.LienFichier(
			r.Context(),
			principal,
			chi.URLParam(r, "sourceId"),
		)
		if !handler.reply(w, err, "lien de la source indisponible", "source_read_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string]string{
			"url":        lien,
			"expires_at": expire.UTC().Format(time.RFC3339),
		})
	}, nil
}

type courseSourceHandler struct {
	logger *slog.Logger
}

func newCourseSourceHandler(
	service courseSourceService,
	logger *slog.Logger,
) (courseSourceHandler, error) {
	if service == nil {
		return courseSourceHandler{}, errors.New("le service des sources de cours est requis")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return courseSourceHandler{logger: logger}, nil
}

func (h courseSourceHandler) principal(
	w stdhttp.ResponseWriter,
	r *stdhttp.Request,
) (application.Principal, bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		return application.Principal{}, false
	}
	return principal, true
}

func (h courseSourceHandler) reply(
	w stdhttp.ResponseWriter,
	err error,
	logMessage, failureCode string,
) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrSourceCoursFormatRefuse):
		writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
	case errors.Is(err, application.ErrSourceCoursTropVolumineux):
		writeAccountError(w, stdhttp.StatusRequestEntityTooLarge, "file_too_large")
	case errors.Is(err, application.ErrSourceCoursFichierRefuse),
		errors.Is(err, application.ErrSourceCoursInvalide):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrSourceCoursDocumentTropLong):
		writeAccountError(w, stdhttp.StatusUnprocessableEntity, "document_too_long")
	case errors.Is(err, application.ErrSourceCoursIntrouvable):
		writeAccountError(w, stdhttp.StatusNotFound, "source_not_found")
	case errors.Is(err, application.ErrSourceCoursCoursIntrouvable):
		writeAccountError(w, stdhttp.StatusNotFound, "course_not_found")
	case errors.Is(err, application.ErrSourceCoursStockageIndispo):
		writeAccountError(w, stdhttp.StatusServiceUnavailable, "storage_unavailable")
	case errors.Is(err, application.ErrExtractionNonConfiguree),
		errors.Is(err, application.ErrExtractionIndisponible):
		writeAccountError(w, stdhttp.StatusServiceUnavailable, "ocr_unavailable")
	case errors.Is(err, application.ErrExtractionAuthentification):
		writeAccountError(w, stdhttp.StatusBadGateway, "ocr_authentication_failed")
	case errors.Is(err, application.ErrExtractionLimiteDebit):
		writeAccountError(w, stdhttp.StatusTooManyRequests, "ocr_rate_limited")
	case errors.Is(err, application.ErrExtractionDocumentRefuse):
		writeAccountError(w, stdhttp.StatusUnprocessableEntity, "document_unreadable")
	case errors.Is(err, application.ErrExtractionReponseInvalide):
		writeAccountError(w, stdhttp.StatusUnprocessableEntity, "ocr_response_invalid")
	case errors.Is(err, application.ErrExtractionDelaiDepasse):
		writeAccountError(w, stdhttp.StatusGatewayTimeout, "ocr_timeout")
	default:
		h.logger.Error(logMessage, "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, failureCode)
	}
	return false
}

func decodeCourseSourceBody(w stdhttp.ResponseWriter, r *stdhttp.Request, target any) bool {
	r.Body = stdhttp.MaxBytesReader(w, r.Body, maxCourseSourceUpdateBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func courseSourceResponseFrom(source application.CourseSource) courseSourceResponse {
	response := courseSourceResponse{
		ID:          source.ID,
		CourseID:    source.CourseID,
		SourceType:  source.SourceType,
		Status:      source.Status,
		FileName:    source.FileName,
		MimeType:    source.MimeType,
		SizeBytes:   source.SizeBytes,
		PageCount:   source.PageCount,
		Text:        source.Text,
		Model:       source.Model,
		Validated:   source.Validated,
		FailureCode: source.FailureCode,
		CreatedAt:   source.CreatedAt,
		Pages:       make([]courseSourcePageResponse, 0, len(source.Pages)),
	}
	for _, page := range source.Pages {
		convertie := courseSourcePageResponse{
			Index:  page.Index,
			Text:   page.Text,
			Header: page.Header,
			Footer: page.Footer,
			Tables: page.Tables,
		}
		for _, image := range page.Images {
			convertie.Images = append(convertie.Images, courseSourceImageResponse{
				ID:           image.ID,
				TopLeftX:     image.TopLeftX,
				TopLeftY:     image.TopLeftY,
				BottomRightX: image.BottomRightX,
				BottomRightY: image.BottomRightY,
				Conservee:    image.StorageKey != "",
			})
		}
		for _, bloc := range page.Blocks {
			convertie.Blocks = append(convertie.Blocks, courseSourceBlockResponse{
				Type:         bloc.Type,
				Content:      bloc.Content,
				TopLeftX:     bloc.TopLeftX,
				TopLeftY:     bloc.TopLeftY,
				BottomRightX: bloc.BottomRightX,
				BottomRightY: bloc.BottomRightY,
			})
		}
		response.Pages = append(response.Pages, convertie)
	}
	return response
}
