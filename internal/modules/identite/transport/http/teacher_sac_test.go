package http

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"mime/multipart"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

type sacFake struct {
	documents []application.SacDocument
	playlists []application.SacPlaylist
	listErr   error
	createErr error
	linkErr   error
	syncCount int64
	syncErr   error
	renameErr error
	removeErr error
	setErr    error
	createPL  application.SacPlaylist
	plErr     error

	input             application.SacDocumentInput
	created           application.SacDocument
	classSetupClassID string
	linkDocID         string
	linkURL           string
	renamedID         string
	renamedTo         string
	setID             string
	setDocs           []string
	deletedID         string
	deletedPL         string
	updateID          string
	updateBody        string
	updateSum         string
	calls             int
}

func (s *sacFake) UploadLimit() int64 { return 1 << 20 }

func (s *sacFake) List(context.Context, application.Principal) ([]application.SacDocument, []application.SacPlaylist, error) {
	s.calls++
	return s.documents, s.playlists, s.listErr
}

func (s *sacFake) Create(_ context.Context, _ application.Principal, input application.SacDocumentInput) (application.SacDocument, error) {
	s.calls++
	s.input = input
	if input.Contenu != nil {
		buffer := new(bytes.Buffer)
		_, _ = buffer.ReadFrom(input.Contenu)
		s.input.Content = buffer.String()
	}
	if s.createErr != nil {
		return application.SacDocument{}, s.createErr
	}
	return s.created, nil
}

func (s *sacFake) CreateClassSetupDocument(
	ctx context.Context,
	principal application.Principal,
	classID string,
	input application.SacDocumentInput,
) (application.SacDocument, error) {
	s.classSetupClassID = classID
	return s.Create(ctx, principal, input)
}

func (s *sacFake) UpdateText(_ context.Context, _ application.Principal, id, content, summary string) error {
	s.calls++
	s.updateID = id
	s.updateBody = content
	s.updateSum = summary
	return s.renameErr
}

func (s *sacFake) Delete(_ context.Context, _ application.Principal, id string) error {
	s.calls++
	s.deletedID = id
	return s.removeErr
}

func (s *sacFake) Sync(context.Context, application.Principal) (int64, error) {
	s.calls++
	return s.syncCount, s.syncErr
}

func (s *sacFake) FileLink(_ context.Context, _ application.Principal, id string) (string, time.Time, error) {
	s.calls++
	s.linkDocID = id
	if s.linkErr != nil {
		return "", time.Time{}, s.linkErr
	}
	return s.linkURL, time.Now().Add(time.Hour), nil
}

func (s *sacFake) CreatePlaylist(_ context.Context, _ application.Principal, name string) (application.SacPlaylist, error) {
	s.calls++
	if s.plErr != nil {
		return application.SacPlaylist{}, s.plErr
	}
	return application.SacPlaylist{ID: "playlist-id", Name: name, DocumentIDs: []string{}}, nil
}

func (s *sacFake) RenamePlaylist(_ context.Context, _ application.Principal, id, name string) error {
	s.calls++
	s.renamedID = id
	s.renamedTo = name
	return s.renameErr
}

func (s *sacFake) DeletePlaylist(_ context.Context, _ application.Principal, id string) error {
	s.calls++
	s.deletedPL = id
	return s.removeErr
}

func (s *sacFake) SetPlaylistDocuments(_ context.Context, _ application.Principal, id string, ids []string) error {
	s.calls++
	s.setID = id
	s.setDocs = ids
	return s.setErr
}

func sacRequest(t *testing.T, method, target, body, contentType string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		validTestPrincipal(t),
	))
}

func sacRouteRequest(t *testing.T, request *stdhttp.Request, params map[string]string) *stdhttp.Request {
	t.Helper()
	routeContext := chi.NewRouteContext()
	for cle, valeur := range params {
		routeContext.URLParams.Add(cle, valeur)
	}
	return request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext))
}

func sacLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&strings.Builder{}, nil))
}

func TestSacHTTPListsDocumentsAndPlaylists(t *testing.T) {
	service := &sacFake{
		documents: []application.SacDocument{{
			ID:       "document-id",
			Title:    "Syllabus Maths",
			Kind:     "cours",
			FileName: "syllabus.pdf",
			Synced:   true,
		}},
		playlists: []application.SacPlaylist{{
			ID:          "playlist-id",
			Name:        "Révisions",
			DocumentIDs: []string{"document-id"},
		}},
	}
	handler, err := NewSacReadHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sacRequest(t, stdhttp.MethodGet, "/api/v1/teachers/sac", "", ""))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut = %d %s", response.Code, response.Body.String())
	}
	for _, champ := range []string{
		`"title":"Syllabus Maths"`,
		`"file_name":"syllabus.pdf"`,
		`"synced":true`,
		`"name":"Révisions"`,
		`"document_ids":["document-id"]`,
	} {
		if !strings.Contains(response.Body.String(), champ) {
			t.Fatalf("champ %s absent: %s", champ, response.Body.String())
		}
	}
}

func TestSacHTTPUploadsDocumentWithFile(t *testing.T) {
	service := &sacFake{
		created: application.SacDocument{ID: "document-id", Title: "Annales", Kind: "exercice"},
	}
	handler, err := NewSacDocumentHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}

	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("title", "Annales 2025")
	_ = writer.WriteField("kind", "exercice")
	_ = writer.WriteField("file_name", "annales.pdf")
	_ = writer.WriteField("file_mime_type", "application/pdf")
	part, err := writer.CreateFormFile("file", "annales.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("%PDF-1.4"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sacRequest(
		t, stdhttp.MethodPost, "/api/v1/teachers/sac/documents", body.String(), writer.FormDataContentType(),
	))

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut = %d %s", response.Code, response.Body.String())
	}
	if service.input.Title != "Annales 2025" || service.input.Kind != "exercice" {
		t.Fatalf("document reçu = %+v", service.input)
	}
	if service.input.FileName != "annales.pdf" || service.input.Size != int64(len("%PDF-1.4")) {
		t.Fatalf("fichier reçu = %+v", service.input)
	}
	if service.input.MimeType != "application/pdf" {
		t.Fatalf("type MIME reçu = %q", service.input.MimeType)
	}
	if service.input.Content != "%PDF-1.4" {
		t.Fatalf("contenu du fichier perdu: %q", service.input.Content)
	}
}

func TestSacHTTPUploadsClassSetupFileForRouteClass(t *testing.T) {
	service := &sacFake{
		created: application.SacDocument{ID: "document-id", Title: "Emploi.pdf"},
	}
	handler, err := NewTeacherClassSetupDocumentHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}
	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("title", "Emploi.pdf")
	_ = writer.WriteField("kind", "cours")
	part, err := writer.CreateFormFile("file", "emploi.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("%PDF"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	classID := "d1b2c3d4-e5f6-4711-8910-111213141516"
	request := sacRouteRequest(
		t,
		sacRequest(
			t,
			stdhttp.MethodPost,
			"/api/v1/teachers/classes/"+classID+"/documents/files",
			body.String(),
			writer.FormDataContentType(),
		),
		map[string]string{"classId": classID},
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusCreated ||
		service.classSetupClassID != classID ||
		service.input.ClassID != classID {
		t.Fatalf(
			"statut=%d routeClass=%q inputClass=%q corps=%s",
			response.Code,
			service.classSetupClassID,
			service.input.ClassID,
			response.Body.String(),
		)
	}
}

func TestSacHTTPAcceptsNoteWithoutFile(t *testing.T) {
	service := &sacFake{created: application.SacDocument{ID: "document-id", Title: "Note"}}
	handler, err := NewSacDocumentHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}

	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("title", "Note de cours")
	_ = writer.WriteField("kind", "cours")
	_ = writer.WriteField("content", "Le contenu du cours")
	_ = writer.Close()

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sacRequest(
		t, stdhttp.MethodPost, "/api/v1/teachers/sac/documents", body.String(), writer.FormDataContentType(),
	))

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut = %d %s", response.Code, response.Body.String())
	}
	if service.input.Contenu != nil {
		t.Fatal("un fichier ne devait pas être transmis")
	}
	if service.input.Content != "Le contenu du cours" {
		t.Fatalf("contenu reçu = %q", service.input.Content)
	}
}

func TestSacHTTPLogsStageForDocumentCreationFailure(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	storageErr := fmt.Errorf(
		"%w: %w",
		application.ErrSacFileStorageWrite,
		testStorageHTTPStatusError{
			status: stdhttp.StatusForbidden,
			code:   "BucketNotFound",
			class:  "object_key",
		},
	)
	handler, err := NewSacDocumentHandler(
		&sacFake{createErr: storageErr},
		logger,
	)
	if err != nil {
		t.Fatal(err)
	}

	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("title", "Capture")
	_ = writer.WriteField("kind", "cours")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sacRequest(
		t,
		stdhttp.MethodPost,
		"/api/v1/teachers/sac/documents",
		body.String(),
		writer.FormDataContentType(),
	))

	if response.Code != stdhttp.StatusInternalServerError ||
		!strings.Contains(logs.String(), "failure_stage=storage_upload") ||
		!strings.Contains(logs.String(), "storage_http_status=403") ||
		!strings.Contains(logs.String(), "storage_error_code=BucketNotFound") ||
		!strings.Contains(logs.String(), "storage_error_class=object_key") {
		t.Fatalf("échec non diagnostiqué: statut=%d logs=%s", response.Code, logs.String())
	}
}

type testStorageHTTPStatusError struct {
	status int
	code   string
	class  string
}

func (e testStorageHTTPStatusError) Error() string {
	return "refus du stockage"
}

func (e testStorageHTTPStatusError) StorageHTTPStatus() int { return e.status }

func (e testStorageHTTPStatusError) StorageErrorCode() string { return e.code }

func (e testStorageHTTPStatusError) StorageErrorClass() string { return e.class }

func TestSacHTTPMapsErrors(t *testing.T) {
	cas := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"stockage absent", application.ErrSacStorageUnavailable, stdhttp.StatusServiceUnavailable, "storage_unavailable"},
		{"fichier refusé", application.ErrSacFileRejected, stdhttp.StatusBadRequest, "file_rejected"},
		{"type de fichier refusé", application.ErrSacTypeMIMERefuse, stdhttp.StatusUnsupportedMediaType, "unsupported_file_type"},
		{"document introuvable", application.ErrSacDocumentNotFound, stdhttp.StatusNotFound, "document_not_found"},
		{"playlist existante", application.ErrSacPlaylistExists, stdhttp.StatusConflict, "playlist_exists"},
		{"playlist introuvable", application.ErrSacPlaylistNotFound, stdhttp.StatusNotFound, "playlist_not_found"},
	}
	for _, test := range cas {
		t.Run(test.name, func(t *testing.T) {
			service := &sacFake{removeErr: test.err}
			handler, err := NewSacDocumentDeleteHandler(service, sacLogger())
			if err != nil {
				t.Fatal(err)
			}
			request := sacRouteRequest(
				t,
				sacRequest(t, stdhttp.MethodDelete, "/api/v1/teachers/sac/documents/document-id", "", ""),
				map[string]string{"documentId": "document-id"},
			)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Fatalf("statut=%d corps=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestSacHTTPUpdatesPlaylist(t *testing.T) {
	service := &sacFake{}
	handler, err := NewSacPlaylistItemHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}
	request := sacRouteRequest(
		t,
		sacRequest(
			t,
			stdhttp.MethodPut,
			"/api/v1/teachers/sac/playlists/playlist-id",
			`{"name":"Bac blanc","document_ids":["d1b2c3d4-e5f6-4711-8910-111213141516"]}`,
			"application/json",
		),
		map[string]string{"playlistId": "playlist-id"},
	)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != stdhttp.StatusNoContent {
		t.Fatalf("statut = %d %s", response.Code, response.Body.String())
	}
	if service.renamedID != "playlist-id" || service.renamedTo != "Bac blanc" {
		t.Fatalf("renommage reçu = %q %q", service.renamedID, service.renamedTo)
	}
	if len(service.setDocs) != 1 || service.setID != "playlist-id" {
		t.Fatalf("documents reçus = %v sur %q", service.setDocs, service.setID)
	}
}

func TestSacHTTPRejectsNonMultipartUpload(t *testing.T) {
	service := &sacFake{}
	handler, err := NewSacDocumentHandler(service, sacLogger())
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, sacRequest(t, stdhttp.MethodPost, "/api/v1/teachers/sac/documents", `{}`, "application/json"))
	if response.Code != stdhttp.StatusUnsupportedMediaType || service.calls != 0 {
		t.Fatalf("statut = %d appels = %d", response.Code, service.calls)
	}
}
