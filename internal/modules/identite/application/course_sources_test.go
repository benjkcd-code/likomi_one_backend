package application

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

var (
	sourceAutreID   = "d1b2c3d4-e5f6-4711-8910-111213141516"
	sourceCoursID   = "e1b2c3d4-e5f6-4711-8910-111213141516"
	sourceInconnuID = "f1b2c3d4-e5f6-4711-8910-111213141516"
	sourceAutreUser = "a2b2c3d4-e5f6-4711-8910-111213141516"
	pdfValide       = append([]byte("%PDF-1.7\n"), []byte("objet pdf")...)
	pngValide       = append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, []byte("image")...)
	jpegValide      = append([]byte{0xff, 0xd8, 0xff, 0xe0}, []byte("image")...)
)

func TestExtrairePDFConserveLOrdreDesPagesEtLeTexte(t *testing.T) {
	repository := newSourceRepositoryFake()
	extracteur := &extractorFake{resultat: ResultatExtraction{
		Modele: "mistral-ocr-latest",
		Pages: []PageExtraite{
			{Index: 2, Markdown: "page trois"},
			{Index: 0, Markdown: "page un"},
			{Index: 1, Markdown: "page deux"},
		},
	}}
	service := newSourceService(t, repository, extracteur, 1<<20, 1<<20)

	source, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "chapitre.pdf",
		Contenu:  pdfValide,
	})
	if err != nil {
		t.Fatalf("Extraire() erreur inattendue: %v", err)
	}

	if source.Status != "ready" || source.PageCount != 3 {
		t.Fatalf("source inattendue: statut=%s pages=%d", source.Status, source.PageCount)
	}
	if len(source.Pages) != 3 || source.Pages[0].Index != 0 || source.Pages[2].Index != 2 {
		t.Fatalf("les pages ne sont pas dans l'ordre: %+v", source.Pages)
	}
	if source.Text != "page un\n\npage deux\n\npage trois" {
		t.Fatalf("texte inattendu: %q", source.Text)
	}
	if source.SourceType != "pdf" || source.MimeType != "application/pdf" {
		t.Fatalf("type inattendu: %s %s", source.SourceType, source.MimeType)
	}
	if extracteur.dernier.TypeMIME != "application/pdf" {
		t.Fatalf("type transmis au fournisseur: %s", extracteur.dernier.TypeMIME)
	}
	if len(repository.extractions) != 1 {
		t.Fatalf("extraction non persistée: %d", len(repository.extractions))
	}
}

func TestExtraireImageUtiliseLeFormatReel(t *testing.T) {
	repository := newSourceRepositoryFake()
	extracteur := &extractorFake{resultat: ResultatExtraction{
		Pages: []PageExtraite{{Index: 0, Markdown: "notes du cahier"}},
	}}
	service := newSourceService(t, repository, extracteur, 1<<20, 1<<20)

	source, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "cahier.jpg",
		Contenu:  jpegValide,
	})
	if err != nil {
		t.Fatalf("Extraire() erreur inattendue: %v", err)
	}
	if source.SourceType != "image" || source.MimeType != "image/jpeg" {
		t.Fatalf("type d'image inattendu: %s %s", source.SourceType, source.MimeType)
	}
	if extracteur.dernier.TypeMIME != "image/jpeg" {
		t.Fatalf("type transmis au fournisseur: %s", extracteur.dernier.TypeMIME)
	}
}

func TestExtraireRefuseUnPDFCorrompu(t *testing.T) {
	service := newSourceService(t, newSourceRepositoryFake(), &extractorFake{}, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "faux.pdf",
		Contenu:  []byte("ceci n'est pas un pdf"),
	})
	if !errors.Is(err, ErrSourceCoursFormatRefuse) {
		t.Fatalf("erreur attendue format refusé, obtenue: %v", err)
	}
}

func TestExtraireRefuseUneImageInvalide(t *testing.T) {
	service := newSourceService(t, newSourceRepositoryFake(), &extractorFake{}, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "faux.png",
		Contenu:  []byte("GIF89a pas une image acceptée"),
	})
	if !errors.Is(err, ErrSourceCoursFormatRefuse) {
		t.Fatalf("erreur attendue format refusé, obtenue: %v", err)
	}
}

func TestExtraireRefuseUneExtensionIncompatible(t *testing.T) {
	service := newSourceService(t, newSourceRepositoryFake(), &extractorFake{}, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "document.png",
		Contenu:  pdfValide,
	})
	if !errors.Is(err, ErrSourceCoursFormatRefuse) {
		t.Fatalf("erreur attendue format refusé, obtenue: %v", err)
	}
}

func TestExtraireRefuseUnFichierTropVolumineux(t *testing.T) {
	service := newSourceService(t, newSourceRepositoryFake(), &extractorFake{}, 16, 16)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "gros.pdf",
		Contenu:  pdfValide,
	})
	if !errors.Is(err, ErrSourceCoursTropVolumineux) {
		t.Fatalf("erreur attendue fichier trop volumineux, obtenue: %v", err)
	}
}

func TestExtraireSansCleApiRepondIndisponible(t *testing.T) {
	service, err := NewCourseSourceService(
		newSourceRepositoryFake(),
		&storageFake{},
		nil,
		time.Hour,
		1<<20,
		1<<20,
		false,
	)
	if err != nil {
		t.Fatalf("NewCourseSourceService() erreur inattendue: %v", err)
	}

	_, err = service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "chapitre.pdf",
		Contenu:  pdfValide,
	})
	if !errors.Is(err, ErrExtractionNonConfiguree) {
		t.Fatalf("erreur attendue extraction non configurée, obtenue: %v", err)
	}
}

func TestExtraireTraduitUneErreurFournisseur(t *testing.T) {
	repository := newSourceRepositoryFake()
	extracteur := &extractorFake{err: ErrExtractionIndisponible}
	service := newSourceService(t, repository, extracteur, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "chapitre.pdf",
		Contenu:  pdfValide,
	})
	if !errors.Is(err, ErrExtractionIndisponible) {
		t.Fatalf("erreur attendue fournisseur indisponible, obtenue: %v", err)
	}
	if len(repository.echecs) != 1 || repository.echecs[0] != "ocr_unavailable" {
		t.Fatalf("code d'échec inattendu: %+v", repository.echecs)
	}
}

func TestExtraireRefuseUneReponseOcrInvalide(t *testing.T) {
	repository := newSourceRepositoryFake()
	extracteur := &extractorFake{resultat: ResultatExtraction{}}
	service := newSourceService(t, repository, extracteur, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "chapitre.pdf",
		Contenu:  pdfValide,
	})
	// Un fournisseur qui ne renvoie aucune page est refusé par l'adaptateur ;
	// ici le service rejette aussi une extraction vide.
	if err == nil {
		t.Fatal("une extraction sans page devait être refusée")
	}
}

func TestExtraireRefuseUnDocumentTropLong(t *testing.T) {
	repository := newSourceRepositoryFake()
	pages := make([]PageExtraite, maxSourcePages+1)
	for index := range pages {
		pages[index] = PageExtraite{Index: index, Markdown: "page"}
	}
	service := newSourceService(t, repository, &extractorFake{
		resultat: ResultatExtraction{Pages: pages},
	}, 1<<20, 1<<20)

	_, err := service.Extraire(context.Background(), teacherPrincipal(), CourseSourceInput{
		FileName: "chapitre.pdf",
		Contenu:  pdfValide,
	})
	if !errors.Is(err, ErrSourceCoursDocumentTropLong) {
		t.Fatalf("erreur attendue document trop long, obtenue: %v", err)
	}
}

func TestModifierCorrigeLeTexteEtValideLaSource(t *testing.T) {
	repository := newSourceRepositoryFake()
	repository.sources[sourceCoursID] = CourseSource{
		ID:         sourceCoursID,
		SourceType: "pdf",
		Status:     "ready",
		PageCount:  2,
		Text:       "page un\n\npage deux",
		Pages: []CourseSourcePage{
			{Index: 0, Text: "page un"},
			{Index: 1, Text: "page deux"},
		},
	}
	repository.owners[sourceCoursID] = testUserIDValue()
	courseID := "c9b2c3d4-e5f6-4711-8910-111213141516"
	repository.coursDuProfesseur = map[string]bool{courseID: true}
	service := newSourceService(t, repository, &extractorFake{}, 1<<20, 1<<20)

	source, err := service.Modifier(context.Background(), teacherPrincipal(), sourceCoursID,
		CourseSourceModification{
			Pages: []CourseSourcePage{
				{Index: 1, Text: "page deux corrigée"},
			},
			Valider:  true,
			CourseID: &courseID,
		})
	if err != nil {
		t.Fatalf("Modifier() erreur inattendue: %v", err)
	}
	if !source.Validated {
		t.Fatal("la source devait être validée")
	}
	if source.CourseID != courseID {
		t.Fatalf("cours associé inattendu: %q", source.CourseID)
	}
	if !strings.Contains(source.Text, "page deux corrigée") {
		t.Fatalf("le texte corrigé n'a pas été conservé: %q", source.Text)
	}
}

func TestModifierRefuseUnCoursInconnu(t *testing.T) {
	repository := newSourceRepositoryFake()
	repository.sources[sourceCoursID] = CourseSource{
		ID:        sourceCoursID,
		Status:    "ready",
		Validated: true,
		Pages:     []CourseSourcePage{{Index: 0, Text: "texte"}},
	}
	repository.owners[sourceCoursID] = testUserIDValue()
	service := newSourceService(t, repository, &extractorFake{}, 1<<20, 1<<20)
	inconnu := "c8b2c3d4-e5f6-4711-8910-111213141516"

	_, err := service.Modifier(context.Background(), teacherPrincipal(), sourceCoursID,
		CourseSourceModification{CourseID: &inconnu})
	if !errors.Is(err, ErrSourceCoursCoursIntrouvable) {
		t.Fatalf("erreur attendue cours introuvable, obtenue: %v", err)
	}
}

func TestSourceIDsValidesDedupliqueEtRefuseUnFormatInvalide(t *testing.T) {
	valides, err := SourceIDsValides([]string{sourceCoursID, "", sourceCoursID})
	if err != nil {
		t.Fatalf("SourceIDsValides() erreur inattendue: %v", err)
	}
	if len(valides) != 1 || valides[0] != sourceCoursID {
		t.Fatalf("identifiants inattendus: %+v", valides)
	}
	if _, err := SourceIDsValides([]string{"pas-un-uuid"}); !errors.Is(err, ErrSourceCoursInvalide) {
		t.Fatalf("erreur attendue identifiant invalide, obtenue: %v", err)
	}
}

func TestLireRefuseLaSourceDUnAutreProfesseur(t *testing.T) {
	repository := newSourceRepositoryFake()
	repository.sources[sourceAutreID] = CourseSource{ID: sourceAutreID, Status: "ready"}
	repository.owners[sourceAutreID] = domaine.UserID(sourceAutreUser)
	service := newSourceService(t, repository, &extractorFake{}, 1<<20, 1<<20)

	_, err := service.Lire(context.Background(), teacherPrincipal(), sourceAutreID)
	if !errors.Is(err, ErrSourceCoursIntrouvable) {
		t.Fatalf("erreur attendue source introuvable, obtenue: %v", err)
	}
}

func TestSupprimerRetireLeFichierStocke(t *testing.T) {
	repository := newSourceRepositoryFake()
	repository.sources[sourceCoursID] = CourseSource{ID: sourceCoursID, Status: "ready"}
	repository.owners[sourceCoursID] = testUserIDValue()
	repository.cles[sourceCoursID] = "teachers/x/sources/y/doc.pdf"
	magasin := &storageFake{}
	service := newSourceServiceWithStorage(t, repository, magasin)

	if err := service.Supprimer(context.Background(), teacherPrincipal(), sourceCoursID); err != nil {
		t.Fatalf("Supprimer() erreur inattendue: %v", err)
	}
	if len(magasin.supprimes) != 2 {
		t.Fatalf("fichiers supprimés inattendus: %+v", magasin.supprimes)
	}
}

func TestExtraireExigeLeRoleProfesseur(t *testing.T) {
	service := newSourceService(t, newSourceRepositoryFake(), &extractorFake{}, 1<<20, 1<<20)

	_, err := service.Extraire(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		CourseSourceInput{FileName: "chapitre.pdf", Contenu: pdfValide},
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("erreur attendue rôle professeur, obtenue: %v", err)
	}
}

func TestRelancerReutiliseLeFichierStocke(t *testing.T) {
	repository := newSourceRepositoryFake()
	repository.sources[sourceCoursID] = CourseSource{
		ID:         sourceCoursID,
		Status:     "failed",
		SourceType: "pdf",
		MimeType:   "application/pdf",
	}
	repository.owners[sourceCoursID] = testUserIDValue()
	repository.cles[sourceCoursID] = "teachers/x/sources/y/doc.pdf"
	magasin := &storageFake{contenus: map[string][]byte{
		"teachers/x/sources/y/doc.pdf": pdfValide,
	}}
	extracteur := &extractorFake{resultat: ResultatExtraction{
		Pages: []PageExtraite{{Index: 0, Markdown: "relu"}},
	}}
	service := newSourceServiceWithStorage(t, repository, magasin)
	service.extracteur = extracteur

	source, err := service.Relancer(context.Background(), teacherPrincipal(), sourceCoursID)
	if err != nil {
		t.Fatalf("Relancer() erreur inattendue: %v", err)
	}
	if source.Status != "ready" || source.Text != "relu" {
		t.Fatalf("source inattendue: %+v", source)
	}
	if !bytes.Equal(extracteur.dernier.Contenu, pdfValide) {
		t.Fatal("le fichier stocké devait être réutilisé")
	}
}

func teacherPrincipal() Principal {
	return authenticatedPrincipal(testUserID, domaine.RoleTeacher)
}

func newSourceService(
	t *testing.T,
	repository *sourceRepositoryFake,
	extracteur ExtracteurDocuments,
	maxPDF, maxImage int64,
) *CourseSourceService {
	t.Helper()
	service, err := NewCourseSourceService(
		repository,
		&storageFake{},
		extracteur,
		time.Hour,
		maxPDF,
		maxImage,
		true,
	)
	if err != nil {
		t.Fatalf("NewCourseSourceService() erreur inattendue: %v", err)
	}
	return service
}

func newSourceServiceWithStorage(
	t *testing.T,
	repository *sourceRepositoryFake,
	magasin stockage.Stockage,
) *CourseSourceService {
	t.Helper()
	service, err := NewCourseSourceService(repository, magasin, &extractorFake{}, time.Hour, 1<<20, 1<<20, true)
	if err != nil {
		t.Fatalf("NewCourseSourceService() erreur inattendue: %v", err)
	}
	return service
}

type extractorFake struct {
	resultat ResultatExtraction
	err      error
	dernier  DocumentAExtraire
	appels   int
}

func (e *extractorFake) Extraire(
	_ context.Context,
	document DocumentAExtraire,
) (ResultatExtraction, error) {
	e.dernier = document
	e.appels++
	if e.err != nil {
		return ResultatExtraction{}, e.err
	}
	return e.resultat, nil
}

type storageFake struct {
	contenus  map[string][]byte
	supprimes []string
}

func (s *storageFake) Enregistrer(_ context.Context, fichier stockage.Fichier, contenu io.Reader) error {
	if s.contenus == nil {
		s.contenus = map[string][]byte{}
	}
	donnees, err := io.ReadAll(contenu)
	if err != nil {
		return err
	}
	s.contenus[fichier.Cle] = donnees
	return nil
}

func (s *storageFake) Ouvrir(_ context.Context, cle string) (io.ReadCloser, error) {
	donnees, existe := s.contenus[cle]
	if !existe {
		return nil, stockage.ErrFichierIntrouvable
	}
	return io.NopCloser(bytes.NewReader(donnees)), nil
}

func (s *storageFake) Supprimer(_ context.Context, cle string) error {
	s.supprimes = append(s.supprimes, cle)
	return nil
}

func (s *storageFake) URLTemporaire(_ context.Context, cle string, _ time.Duration) (string, error) {
	return "https://storage.example.test/" + cle, nil
}

type sourceRepositoryFake struct {
	sources           map[string]CourseSource
	owners            map[string]domaine.UserID
	cles              map[string]string
	coursDuProfesseur map[string]bool
	extractions       map[string]CourseSourceExtraction
	echecs            []string
	creations         []CourseSourceCreation
	compteur          int
}

func newSourceRepositoryFake() *sourceRepositoryFake {
	return &sourceRepositoryFake{
		sources:           map[string]CourseSource{},
		owners:            map[string]domaine.UserID{},
		cles:              map[string]string{},
		coursDuProfesseur: map[string]bool{},
		extractions:       map[string]CourseSourceExtraction{},
	}
}

func (r *sourceRepositoryFake) CreateCourseSource(
	_ context.Context,
	owner domaine.UserID,
	input CourseSourceCreation,
) (CourseSource, error) {
	r.compteur++
	id := "source-" + string(rune('a'+r.compteur-1))
	source := CourseSource{
		ID:         id,
		CourseID:   input.CourseID,
		SourceType: input.Type,
		Status:     "processing",
		FileName:   input.FileName,
		MimeType:   input.MimeType,
		SizeBytes:  input.Size,
		Pages:      []CourseSourcePage{},
		CreatedAt:  time.Now().UTC(),
	}
	r.sources[id] = source
	r.owners[id] = owner
	r.cles[id] = input.Cle
	r.creations = append(r.creations, input)
	return source, nil
}

func (r *sourceRepositoryFake) CourseOwnedByTeacher(
	_ context.Context,
	_ domaine.UserID,
	courseID string,
) (bool, error) {
	return r.coursDuProfesseur[courseID], nil
}

func (r *sourceRepositoryFake) UpdateCourseSourceExtraction(
	_ context.Context,
	owner domaine.UserID,
	sourceID string,
	extraction CourseSourceExtraction,
) error {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return err
	}
	source.Status = "ready"
	source.PageCount = extraction.PageCount
	source.Text = extraction.Texte
	source.Pages = extraction.Pages
	source.Model = extraction.Modele
	r.sources[source.ID] = source
	r.extractions[sourceID] = extraction
	return nil
}

func (r *sourceRepositoryFake) FailCourseSource(
	_ context.Context,
	owner domaine.UserID,
	sourceID, code string,
) error {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return err
	}
	source.Status = "failed"
	source.FailureCode = code
	r.sources[sourceID] = source
	r.echecs = append(r.echecs, code)
	return nil
}

func (r *sourceRepositoryFake) ListCourseSources(
	_ context.Context,
	owner domaine.UserID,
	courseID string,
) ([]CourseSource, error) {
	resultat := make([]CourseSource, 0, len(r.sources))
	for _, source := range r.sources {
		if r.owners[source.ID] != owner {
			continue
		}
		if courseID != "" && source.CourseID != courseID {
			continue
		}
		resultat = append(resultat, source)
	}
	return resultat, nil
}

func (r *sourceRepositoryFake) GetCourseSource(
	_ context.Context,
	owner domaine.UserID,
	sourceID string,
) (CourseSource, error) {
	return r.get(owner, sourceID)
}

func (r *sourceRepositoryFake) UpdateCourseSourceText(
	_ context.Context,
	owner domaine.UserID,
	sourceID, texte string,
	pages []CourseSourcePage,
) error {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return err
	}
	source.Text = texte
	source.Pages = pages
	r.sources[sourceID] = source
	return nil
}

func (r *sourceRepositoryFake) ValidateCourseSource(
	_ context.Context,
	owner domaine.UserID,
	sourceID string,
) error {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return err
	}
	source.Validated = true
	r.sources[sourceID] = source
	return nil
}

func (r *sourceRepositoryFake) AssociateCourseSource(
	_ context.Context,
	owner domaine.UserID,
	sourceID, courseID string,
) error {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return err
	}
	source.CourseID = courseID
	r.sources[sourceID] = source
	return nil
}

func (r *sourceRepositoryFake) DeleteCourseSource(
	_ context.Context,
	owner domaine.UserID,
	sourceID string,
) (string, error) {
	if _, err := r.get(owner, sourceID); err != nil {
		return "", err
	}
	delete(r.sources, sourceID)
	delete(r.owners, sourceID)
	cle := r.cles[sourceID]
	delete(r.cles, sourceID)
	return cle, nil
}

func (r *sourceRepositoryFake) GetCourseSourceFile(
	_ context.Context,
	owner domaine.UserID,
	sourceID string,
) (CourseSourceFile, error) {
	source, err := r.get(owner, sourceID)
	if err != nil {
		return CourseSourceFile{}, err
	}
	return CourseSourceFile{
		Cle:      r.cles[sourceID],
		MimeType: source.MimeType,
		Nom:      source.FileName,
	}, nil
}

func (r *sourceRepositoryFake) get(owner domaine.UserID, sourceID string) (CourseSource, error) {
	source, existe := r.sources[sourceID]
	if !existe || r.owners[sourceID] != owner {
		return CourseSource{}, ErrSourceCoursIntrouvable
	}
	return source, nil
}

var _ CourseSourceRepository = (*sourceRepositoryFake)(nil)
