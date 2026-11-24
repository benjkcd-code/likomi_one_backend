package http

import (
	"bytes"
	"context"
	"encoding/json"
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

const httpTestSourceID = "f1b2c3d4-e5f6-4711-8910-111213141516"

type courseSourceServiceStub struct {
	source    application.CourseSource
	sources   []application.CourseSource
	err       error
	input     application.CourseSourceInput
	sourceID  string
	modif     application.CourseSourceModification
	supprimee bool
	lien      string
}

func (s *courseSourceServiceStub) Extraire(
	_ context.Context,
	_ application.Principal,
	input application.CourseSourceInput,
) (application.CourseSource, error) {
	s.input = input
	return s.source, s.err
}

func (s *courseSourceServiceStub) Relancer(
	_ context.Context,
	_ application.Principal,
	sourceID string,
) (application.CourseSource, error) {
	s.sourceID = sourceID
	return s.source, s.err
}

func (s *courseSourceServiceStub) Lister(
	_ context.Context,
	_ application.Principal,
	_ string,
) ([]application.CourseSource, error) {
	return s.sources, s.err
}

func (s *courseSourceServiceStub) Lire(
	_ context.Context,
	_ application.Principal,
	sourceID string,
) (application.CourseSource, error) {
	s.sourceID = sourceID
	return s.source, s.err
}

func (s *courseSourceServiceStub) Modifier(
	_ context.Context,
	_ application.Principal,
	sourceID string,
	modification application.CourseSourceModification,
) (application.CourseSource, error) {
	s.sourceID = sourceID
	s.modif = modification
	return s.source, s.err
}

func (s *courseSourceServiceStub) Supprimer(
	_ context.Context,
	_ application.Principal,
	sourceID string,
) error {
	s.sourceID = sourceID
	s.supprimee = true
	return s.err
}

func (s *courseSourceServiceStub) LienFichier(
	_ context.Context,
	_ application.Principal,
	sourceID string,
) (string, time.Time, error) {
	s.sourceID = sourceID
	return s.lien, time.Now().UTC(), s.err
}

func (s *courseSourceServiceStub) TailleMaxUpload() int64 {
	return 1 << 20
}

func TestCourseSourceCreateHTTPImporteUnPDF(t *testing.T) {
	service := &courseSourceServiceStub{source: application.CourseSource{
		ID:         httpTestSourceID,
		SourceType: "pdf",
		Status:     "ready",
		FileName:   "chapitre.pdf",
		MimeType:   "application/pdf",
		SizeBytes:  12,
		PageCount:  2,
		Text:       "page un\n\npage deux",
		Pages: []application.CourseSourcePage{
			{Index: 0, Text: "page un"},
			{Index: 1, Text: "page deux"},
		},
		Model:     "mistral-ocr-latest",
		CreatedAt: time.Now().UTC(),
	}}
	handler, err := NewCourseSourceCreateHandler(
		service,
		slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
	)
	if err != nil {
		t.Fatalf("NewCourseSourceCreateHandler() erreur inattendue: %v", err)
	}

	response := httptest.NewRecorder()
	handler(response, multipartSourceRequest(t, "chapitre.pdf", []byte("%PDF-1.7"), map[string]string{
		"course_id": httpTestCourseID,
	}))

	if response.Code != stdhttp.StatusCreated {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.input.FileName != "chapitre.pdf" || service.input.CourseID != httpTestCourseID {
		t.Fatalf("entrée inattendue: %+v", service.input)
	}
	if !bytes.Equal(service.input.Contenu, []byte("%PDF-1.7")) {
		t.Fatal("le contenu du fichier n'a pas été transmis")
	}

	var body courseSourceResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body.ID != httpTestSourceID || body.PageCount != 2 || len(body.Pages) != 2 {
		t.Fatalf("réponse inattendue: %+v", body)
	}
	if body.Pages[1].Text != "page deux" {
		t.Fatalf("page inattendue: %+v", body.Pages[1])
	}
}

func TestCourseSourceCreateHTTPRefuseSansFichier(t *testing.T) {
	handler, err := NewCourseSourceCreateHandler(&courseSourceServiceStub{}, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceCreateHandler() erreur inattendue: %v", err)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("course_id", httpTestCourseID)
	_ = writer.Close()
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/teachers/course-sources", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request = request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusBadRequest {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestCourseSourceCreateHTTPRefuseUnTypeNonMultipart(t *testing.T) {
	handler, err := NewCourseSourceCreateHandler(&courseSourceServiceStub{}, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceCreateHandler() erreur inattendue: %v", err)
	}
	request := httptest.NewRequest(
		stdhttp.MethodPost,
		"/api/v1/teachers/course-sources",
		strings.NewReader(`{}`),
	)
	request.Header.Set("Content-Type", "application/json")

	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnsupportedMediaType {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestCourseSourceCreateHTTPTraduitLesErreurs(t *testing.T) {
	tests := []struct {
		nom    string
		err    error
		statut int
		code   string
	}{
		{nom: "format", err: application.ErrSourceCoursFormatRefuse, statut: stdhttp.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{nom: "taille", err: application.ErrSourceCoursTropVolumineux, statut: stdhttp.StatusRequestEntityTooLarge, code: "file_too_large"},
		{nom: "corrompu", err: application.ErrExtractionDocumentRefuse, statut: stdhttp.StatusUnprocessableEntity, code: "document_unreadable"},
		{nom: "clé absente", err: application.ErrExtractionNonConfiguree, statut: stdhttp.StatusServiceUnavailable, code: "ocr_unavailable"},
		{nom: "fournisseur", err: application.ErrExtractionIndisponible, statut: stdhttp.StatusServiceUnavailable, code: "ocr_unavailable"},
		{nom: "délai", err: application.ErrExtractionDelaiDepasse, statut: stdhttp.StatusGatewayTimeout, code: "ocr_timeout"},
		{nom: "réponse", err: application.ErrExtractionReponseInvalide, statut: stdhttp.StatusUnprocessableEntity, code: "ocr_response_invalid"},
		{nom: "débit", err: application.ErrExtractionLimiteDebit, statut: stdhttp.StatusTooManyRequests, code: "ocr_rate_limited"},
		{nom: "stockage", err: application.ErrSourceCoursStockageIndispo, statut: stdhttp.StatusServiceUnavailable, code: "storage_unavailable"},
	}

	for _, test := range tests {
		t.Run(test.nom, func(t *testing.T) {
			service := &courseSourceServiceStub{err: test.err}
			handler, err := NewCourseSourceCreateHandler(service, nil)
			if err != nil {
				t.Fatalf("NewCourseSourceCreateHandler() erreur inattendue: %v", err)
			}
			response := httptest.NewRecorder()
			handler(response, multipartSourceRequest(t, "chapitre.pdf", []byte("%PDF-1.7"), nil))

			if response.Code != test.statut {
				t.Fatalf("statut = %d, attendu %d", response.Code, test.statut)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("réponse illisible: %v", err)
			}
			if body["error"] != test.code {
				t.Fatalf("code = %q, attendu %q", body["error"], test.code)
			}
		})
	}
}

func TestCourseSourceUpdateHTTPEnregistreLesCorrections(t *testing.T) {
	service := &courseSourceServiceStub{source: application.CourseSource{
		ID:        httpTestSourceID,
		Status:    "ready",
		Validated: true,
		Pages:     []application.CourseSourcePage{{Index: 0, Text: "corrigé"}},
		CreatedAt: time.Now().UTC(),
	}}
	handler, err := NewCourseSourceUpdateHandler(service, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceUpdateHandler() erreur inattendue: %v", err)
	}

	request := sourceRequest(
		t,
		stdhttp.MethodPatch,
		`{"text":"texte corrigé","pages":[{"index":0,"text":"page corrigée"}],"validated":true,"course_id":"`+httpTestCourseID+`"}`,
	)
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d (%s)", response.Code, response.Body.String())
	}
	if service.sourceID != httpTestSourceID {
		t.Fatalf("source inattendue: %q", service.sourceID)
	}
	if service.modif.Texte == nil || *service.modif.Texte != "texte corrigé" {
		t.Fatalf("texte inattendu: %+v", service.modif.Texte)
	}
	if len(service.modif.Pages) != 1 || service.modif.Pages[0].Text != "page corrigée" {
		t.Fatalf("pages inattendues: %+v", service.modif.Pages)
	}
	if !service.modif.Valider {
		t.Fatal("la validation devait être transmise")
	}
	if service.modif.CourseID == nil || *service.modif.CourseID != httpTestCourseID {
		t.Fatalf("cours inattendu: %+v", service.modif.CourseID)
	}
}

func TestCourseSourceUpdateHTTPRefuseUnCorpsSansChamp(t *testing.T) {
	handler, err := NewCourseSourceUpdateHandler(&courseSourceServiceStub{}, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceUpdateHandler() erreur inattendue: %v", err)
	}
	response := httptest.NewRecorder()
	handler(response, sourceRequest(t, stdhttp.MethodPatch, `{}`))

	if response.Code != stdhttp.StatusBadRequest {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func TestCourseSourceReadHTTPRefuseUneSourceInconnue(t *testing.T) {
	service := &courseSourceServiceStub{err: application.ErrSourceCoursIntrouvable}
	handler, err := NewCourseSourceReadHandler(service, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceReadHandler() erreur inattendue: %v", err)
	}
	response := httptest.NewRecorder()
	handler(response, sourceRequest(t, stdhttp.MethodGet, ""))

	if response.Code != stdhttp.StatusNotFound {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	var body map[string]string
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	if body["error"] != "source_not_found" {
		t.Fatalf("code inattendu: %q", body["error"])
	}
}

func TestCourseSourceDeleteHTTPRepondSansContenu(t *testing.T) {
	service := &courseSourceServiceStub{}
	handler, err := NewCourseSourceDeleteHandler(service, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceDeleteHandler() erreur inattendue: %v", err)
	}
	response := httptest.NewRecorder()
	handler(response, sourceRequest(t, stdhttp.MethodDelete, ""))

	if response.Code != stdhttp.StatusNoContent {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	if !service.supprimee {
		t.Fatal("la source devait être supprimée")
	}
}

func TestCourseSourceFileHTTPRevoieUnLien(t *testing.T) {
	service := &courseSourceServiceStub{lien: "https://storage.example.test/doc.pdf"}
	handler, err := NewCourseSourceFileHandler(service, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceFileHandler() erreur inattendue: %v", err)
	}
	response := httptest.NewRecorder()
	handler(response, sourceRequest(t, stdhttp.MethodGet, ""))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("réponse illisible: %v", err)
	}
	if body["url"] != service.lien || body["expires_at"] == "" {
		t.Fatalf("réponse inattendue: %+v", body)
	}
}

func TestCourseSourceRetryHTTPRelanceLExtraction(t *testing.T) {
	service := &courseSourceServiceStub{source: application.CourseSource{
		ID:        httpTestSourceID,
		Status:    "ready",
		CreatedAt: time.Now().UTC(),
	}}
	handler, err := NewCourseSourceRetryHandler(service, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceRetryHandler() erreur inattendue: %v", err)
	}
	response := httptest.NewRecorder()
	handler(response, sourceRequest(t, stdhttp.MethodPost, ""))

	if response.Code != stdhttp.StatusOK {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
	if service.sourceID != httpTestSourceID {
		t.Fatalf("source inattendue: %q", service.sourceID)
	}
}

func TestCourseSourceHTTPExigeUneSession(t *testing.T) {
	handler, err := NewCourseSourceListHandler(&courseSourceServiceStub{}, nil)
	if err != nil {
		t.Fatalf("NewCourseSourceListHandler() erreur inattendue: %v", err)
	}
	request := httptest.NewRequest(stdhttp.MethodGet, "/api/v1/teachers/course-sources", nil)
	response := httptest.NewRecorder()
	handler(response, request)

	if response.Code != stdhttp.StatusUnauthorized {
		t.Fatalf("statut inattendu: %d", response.Code)
	}
}

func multipartSourceRequest(
	t *testing.T,
	nom string,
	contenu []byte,
	champs map[string]string,
) *stdhttp.Request {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for cle, valeur := range champs {
		_ = writer.WriteField(cle, valeur)
	}
	partie, err := writer.CreateFormFile("file", nom)
	if err != nil {
		t.Fatalf("préparer le fichier multipart: %v", err)
	}
	if _, err := partie.Write(contenu); err != nil {
		t.Fatalf("écrire le fichier multipart: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("fermer le multipart: %v", err)
	}
	request := httptest.NewRequest(stdhttp.MethodPost, "/api/v1/teachers/course-sources", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}

func sourceRequest(t *testing.T, method, body string) *stdhttp.Request {
	t.Helper()
	request := httptest.NewRequest(
		method,
		"/api/v1/teachers/course-sources/"+httpTestSourceID,
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("sourceId", httpTestSourceID)
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		routeContext,
	))
	return request.WithContext(context.WithValue(
		request.Context(),
		principalContextKey{},
		teacherTestPrincipal(t),
	))
}
