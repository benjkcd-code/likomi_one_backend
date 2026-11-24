package http

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	stdhttp "net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const maxSacMultipartMemory = 8 << 20

type sacReader interface {
	List(context.Context, application.Principal) ([]application.SacDocument, []application.SacPlaylist, error)
}

type sacWriter interface {
	Create(context.Context, application.Principal, application.SacDocumentInput) (application.SacDocument, error)
	UpdateText(context.Context, application.Principal, string, string, string) error
	Delete(context.Context, application.Principal, string) error
	Sync(context.Context, application.Principal) (int64, error)
	FileLink(context.Context, application.Principal, string) (string, time.Time, error)
	CreatePlaylist(context.Context, application.Principal, string) (application.SacPlaylist, error)
	RenamePlaylist(context.Context, application.Principal, string, string) error
	DeletePlaylist(context.Context, application.Principal, string) error
	SetPlaylistDocuments(context.Context, application.Principal, string, []string) error
	UploadLimit() int64
}

type classSetupSacWriter interface {
	CreateClassSetupDocument(
		context.Context,
		application.Principal,
		string,
		application.SacDocumentInput,
	) (application.SacDocument, error)
	UploadLimit() int64
}

type classSacDocumentsService interface {
	List(context.Context, application.Principal, string) ([]string, error)
	Replace(context.Context, application.Principal, string, []string) error
	ReplaceSubject(context.Context, application.Principal, string, string, []string) error
}

type sacDocumentResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	Content   string    `json:"content"`
	Summary   string    `json:"summary"`
	ClassName string    `json:"class_name"`
	FileName  string    `json:"file_name"`
	MimeType  string    `json:"mime_type"`
	SizeBytes int64     `json:"size_bytes"`
	Synced    bool      `json:"synced"`
	CreatedAt time.Time `json:"created_at"`
}

type sacPlaylistResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	DocumentIDs []string `json:"document_ids"`
}

type sacResponse struct {
	Documents []sacDocumentResponse `json:"documents"`
	Playlists []sacPlaylistResponse `json:"playlists"`
}

func NewSacReadHandler(service sacReader, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		documents, playlists, err := service.List(r.Context(), principal)
		if !handler.reply(w, err, "lecture du sac indisponible", "sac_unavailable") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, sacResponse{
			Documents: sacDocumentsResponse(documents),
			Playlists: sacPlaylistsResponse(playlists),
		})
	}, nil
}

func NewTeacherClassDocumentsReadHandler(
	service classSacDocumentsService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, errors.New("le service des documents de classe est requis")
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		documentIDs, err := service.List(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
		)
		if !handler.reply(w, err, "lecture des documents de classe impossible", "class_documents_unavailable") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string][]string{
			"document_ids": documentIDs,
		})
	}, nil
}

func NewTeacherClassDocumentsReplaceHandler(
	service classSacDocumentsService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, errors.New("le service des documents de classe est requis")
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
		var request struct {
			DocumentIDs *[]string `json:"document_ids"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		if request.DocumentIDs == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if !handler.reply(w, service.Replace(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			*request.DocumentIDs,
		), "mise à jour des documents de classe impossible", "class_documents_save_failed") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}

func NewTeacherClassSubjectDocumentsReplaceHandler(
	service classSacDocumentsService,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, errors.New("le service des documents de matière est requis")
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
		var request struct {
			DocumentIDs *[]string `json:"document_ids"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		if request.DocumentIDs == nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		if !handler.reply(w, service.ReplaceSubject(
			r.Context(),
			principal,
			chi.URLParam(r, "classId"),
			chi.URLParam(r, "subjectId"),
			*request.DocumentIDs,
		), "mise à jour des documents de matière impossible", "subject_documents_save_failed") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}

func NewSacDocumentHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return newSacDocumentUploadHandler(
		handler,
		service.UploadLimit(),
		nil,
		func(ctx context.Context, principal application.Principal, _ *stdhttp.Request, input application.SacDocumentInput) (application.SacDocument, error) {
			return service.Create(ctx, principal, input)
		},
	), nil
}

func NewTeacherClassSetupDocumentHandler(
	service classSetupSacWriter,
	logger *slog.Logger,
) (stdhttp.HandlerFunc, error) {
	if service == nil {
		return nil, errors.New("le service d'ajout de fichier à la classe est requis")
	}
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return newSacDocumentUploadHandler(
		handler,
		service.UploadLimit(),
		func(r *stdhttp.Request) string {
			return chi.URLParam(r, "classId")
		},
		func(
			ctx context.Context,
			principal application.Principal,
			r *stdhttp.Request,
			input application.SacDocumentInput,
		) (application.SacDocument, error) {
			return service.CreateClassSetupDocument(
				ctx,
				principal,
				chi.URLParam(r, "classId"),
				input,
			)
		},
	), nil
}

func newSacDocumentUploadHandler(
	handler sacHandler,
	uploadLimit int64,
	classIDFromRequest func(*stdhttp.Request) string,
	create func(context.Context, application.Principal, *stdhttp.Request, application.SacDocumentInput) (application.SacDocument, error),
) stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "multipart/form-data" {
			writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
			return
		}

		r.Body = stdhttp.MaxBytesReader(w, r.Body, uploadLimit+(1<<20))
		if err := r.ParseMultipartForm(maxSacMultipartMemory); err != nil {
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()

		input := application.SacDocumentInput{
			Title:    r.FormValue("title"),
			Kind:     r.FormValue("kind"),
			Content:  r.FormValue("content"),
			Summary:  r.FormValue("summary"),
			FileName: r.FormValue("file_name"),
			MimeType: r.FormValue("file_mime_type"),
		}
		if classIDFromRequest == nil {
			input.ClassID = r.FormValue("class_id")
		} else {
			input.ClassID = classIDFromRequest(r)
		}
		file, header, err := r.FormFile("file")
		switch {
		case err == nil:
			defer file.Close()
			input.Contenu = file
			input.Size = header.Size
			if input.FileName == "" {
				input.FileName = header.Filename
			}
			if input.MimeType == "" {
				input.MimeType = header.Header.Get("Content-Type")
			}
		case errors.Is(err, stdhttp.ErrMissingFile):
			// Une note sans fichier reste valide.
		default:
			writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
			return
		}

		document, err := create(r.Context(), principal, r, input)
		if !handler.reply(w, err, "création du document impossible", "sac_write_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, sacDocumentResponseFrom(document))
	}
}

func NewSacDocumentTextHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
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
		var request struct {
			Content string `json:"content"`
			Summary string `json:"summary"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		err = service.UpdateText(
			r.Context(),
			principal,
			chi.URLParam(r, "documentId"),
			request.Content,
			request.Summary,
		)
		if !handler.reply(w, err, "mise à jour du document impossible", "sac_write_failed") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}

func NewSacDocumentDeleteHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		err := service.Delete(r.Context(), principal, chi.URLParam(r, "documentId"))
		if !handler.reply(w, err, "suppression du document impossible", "sac_write_failed") {
			return
		}
		w.WriteHeader(stdhttp.StatusNoContent)
	}, nil
}

func NewSacDocumentLinkHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		lien, expire, err := service.FileLink(
			r.Context(),
			principal,
			chi.URLParam(r, "documentId"),
		)
		if !handler.reply(w, err, "lien du document indisponible", "sac_unavailable") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string]string{
			"url":        lien,
			"expires_at": expire.UTC().Format(time.RFC3339),
		})
	}, nil
}

func NewSacSyncHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		principal, ok := handler.principal(w, r)
		if !ok {
			return
		}
		count, err := service.Sync(r.Context(), principal)
		if !handler.reply(w, err, "synchronisation du sac impossible", "sac_write_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusOK, map[string]int64{"synced": count})
	}, nil
}

func NewSacPlaylistHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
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
		var request struct {
			Name string `json:"name"`
		}
		if !decodeTeacherCourseBody(w, r, &request) {
			return
		}
		playlist, err := service.CreatePlaylist(r.Context(), principal, request.Name)
		if !handler.reply(w, err, "création de la playlist impossible", "sac_write_failed") {
			return
		}
		writeTeacherJSON(w, stdhttp.StatusCreated, sacPlaylistResponseFrom(playlist))
	}, nil
}

func NewSacPlaylistItemHandler(service sacWriter, logger *slog.Logger) (stdhttp.HandlerFunc, error) {
	handler, err := newSacHandler(logger)
	if err != nil {
		return nil, err
	}
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		playlistID := chi.URLParam(r, "playlistId")
		switch r.Method {
		case stdhttp.MethodDelete:
			principal, ok := handler.principal(w, r)
			if !ok {
				return
			}
			if err := service.DeletePlaylist(r.Context(), principal, playlistID); !handler.reply(w, err, "suppression de la playlist impossible", "sac_write_failed") {
				return
			}
			w.WriteHeader(stdhttp.StatusNoContent)
		case stdhttp.MethodPut:
			if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
				writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_media_type")
				return
			}
			principal, ok := handler.principal(w, r)
			if !ok {
				return
			}
			var request struct {
				Name        *string  `json:"name"`
				DocumentIDs []string `json:"document_ids"`
			}
			if !decodeTeacherCourseBody(w, r, &request) {
				return
			}
			if request.Name != nil {
				if err := service.RenamePlaylist(r.Context(), principal, playlistID, *request.Name); !handler.reply(w, err, "renommage de la playlist impossible", "sac_write_failed") {
					return
				}
			}
			if request.DocumentIDs != nil {
				if err := service.SetPlaylistDocuments(r.Context(), principal, playlistID, request.DocumentIDs); !handler.reply(w, err, "playlist impossible à mettre à jour", "sac_write_failed") {
					return
				}
			}
			w.WriteHeader(stdhttp.StatusNoContent)
		default:
			w.WriteHeader(stdhttp.StatusMethodNotAllowed)
		}
	}, nil
}

type sacHandler struct {
	logger *slog.Logger
}

func newSacHandler(logger *slog.Logger) (sacHandler, error) {
	if logger == nil {
		logger = slog.Default()
	}
	return sacHandler{logger: logger}, nil
}

func (h sacHandler) principal(w stdhttp.ResponseWriter, r *stdhttp.Request) (application.Principal, bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
		return application.Principal{}, false
	}
	return principal, true
}

func (h sacHandler) reply(w stdhttp.ResponseWriter, err error, logMessage, failureCode string) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, application.ErrUnauthenticated):
		writeAuthError(w, stdhttp.StatusUnauthorized, "unauthorized")
	case errors.Is(err, application.ErrTeacherRoleRequired):
		writeAccountError(w, stdhttp.StatusForbidden, "teacher_role_required")
	case errors.Is(err, application.ErrInvalidSacDocument),
		errors.Is(err, application.ErrInvalidSacPlaylist):
		writeAccountError(w, stdhttp.StatusBadRequest, "invalid_request")
	case errors.Is(err, application.ErrSacFileRejected):
		writeAccountError(w, stdhttp.StatusBadRequest, "file_rejected")
	case errors.Is(err, application.ErrSacTypeMIMERefuse):
		writeAccountError(w, stdhttp.StatusUnsupportedMediaType, "unsupported_file_type")
	case errors.Is(err, application.ErrSacDocumentNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "document_not_found")
	case errors.Is(err, application.ErrAgendaClassNotAssigned):
		writeAccountError(w, stdhttp.StatusForbidden, "class_not_assigned")
	case errors.Is(err, application.ErrSacPlaylistNotFound):
		writeAccountError(w, stdhttp.StatusNotFound, "playlist_not_found")
	case errors.Is(err, application.ErrSacPlaylistExists):
		writeAccountError(w, stdhttp.StatusConflict, "playlist_exists")
	case errors.Is(err, application.ErrSacStorageUnavailable):
		writeAccountError(w, stdhttp.StatusServiceUnavailable, "storage_unavailable")
	case errors.Is(err, application.ErrSacFileStorageWrite):
		logArgs := []any{
			"error_type", errorType(err),
			"failure_stage", "storage_upload",
		}
		var storageStatus interface{ StorageHTTPStatus() int }
		if errors.As(err, &storageStatus) {
			logArgs = append(logArgs, "storage_http_status", storageStatus.StorageHTTPStatus())
		}
		var storageCode interface{ StorageErrorCode() string }
		if errors.As(err, &storageCode) && storageCode.StorageErrorCode() != "" {
			logArgs = append(logArgs, "storage_error_code", storageCode.StorageErrorCode())
		}
		var storageClass interface{ StorageErrorClass() string }
		if errors.As(err, &storageClass) && storageClass.StorageErrorClass() != "" {
			logArgs = append(logArgs, "storage_error_class", storageClass.StorageErrorClass())
		}
		h.logger.Error(logMessage, logArgs...)
		writeAccountError(w, stdhttp.StatusInternalServerError, failureCode)
	case errors.Is(err, application.ErrSacDocumentDatabaseWrite):
		h.logger.Error(
			logMessage,
			"error_type", errorType(err),
			"failure_stage", "database_persistence",
		)
		writeAccountError(w, stdhttp.StatusInternalServerError, failureCode)
	default:
		h.logger.Error(logMessage, "error_type", errorType(err))
		writeAccountError(w, stdhttp.StatusInternalServerError, failureCode)
	}
	return false
}

func sacDocumentsResponse(documents []application.SacDocument) []sacDocumentResponse {
	result := make([]sacDocumentResponse, 0, len(documents))
	for _, document := range documents {
		result = append(result, sacDocumentResponseFrom(document))
	}
	return result
}

func sacDocumentResponseFrom(document application.SacDocument) sacDocumentResponse {
	return sacDocumentResponse{
		ID:        document.ID,
		Title:     document.Title,
		Kind:      document.Kind,
		Content:   document.Content,
		Summary:   document.Summary,
		ClassName: document.ClassName,
		FileName:  document.FileName,
		MimeType:  document.MimeType,
		SizeBytes: document.SizeBytes,
		Synced:    document.Synced,
		CreatedAt: document.CreatedAt,
	}
}

func sacPlaylistsResponse(playlists []application.SacPlaylist) []sacPlaylistResponse {
	result := make([]sacPlaylistResponse, 0, len(playlists))
	for _, playlist := range playlists {
		result = append(result, sacPlaylistResponseFrom(playlist))
	}
	return result
}

func sacPlaylistResponseFrom(playlist application.SacPlaylist) sacPlaylistResponse {
	ids := playlist.DocumentIDs
	if ids == nil {
		ids = []string{}
	}
	return sacPlaylistResponse{
		ID:          playlist.ID,
		Name:        playlist.Name,
		DocumentIDs: ids,
	}
}
