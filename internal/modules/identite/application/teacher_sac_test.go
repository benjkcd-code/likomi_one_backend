package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

const sacDocumentID = "f1b2c3d4-e5f6-4711-8910-111213141516"

type sacRepositoryStub struct {
	documents []SacDocument
	playlists []SacPlaylist

	createdID     string
	createdInput  SacDocumentInput
	createdBucket string
	createdKey    string
	createdFile   bool
	createErr     error

	deletedFile SacFileReference
	deleteErr   error

	fileRef              SacFileReference
	fileErr              error
	studentFileRef       SacFileReference
	studentFileErr       error
	classDocuments       []StudentClassDocument
	classDocumentFileRef SacFileReference
	classDocumentFileErr error
	updatedID            string
	syncCount            int64
	classIDs             []string
	classCheckErr        error
	classCheckCount      int
	classCheckID         string
	calls                int
}

func (s *sacRepositoryStub) ListSacDocuments(context.Context, domaine.UserID) ([]SacDocument, error) {
	s.calls++
	return s.documents, nil
}

func (s *sacRepositoryStub) CreateSacDocument(
	_ context.Context,
	_ domaine.UserID,
	input SacDocumentInput,
	bucket string,
	key string,
	hasFile bool,
) (SacDocument, error) {
	s.calls++
	s.createdInput = input
	s.createdBucket = bucket
	s.createdKey = key
	s.createdFile = hasFile
	if s.createErr != nil {
		return SacDocument{}, s.createErr
	}
	return SacDocument{ID: sacDocumentID, Title: input.Title, Kind: input.Kind}, nil
}

func (s *sacRepositoryStub) UpdateSacDocumentText(_ context.Context, _ domaine.UserID, id, _, _ string) error {
	s.calls++
	s.updatedID = id
	return nil
}

func (s *sacRepositoryStub) DeleteSacDocument(
	context.Context,
	domaine.UserID,
	string,
) (SacFileReference, error) {
	s.calls++
	return s.deletedFile, s.deleteErr
}

func (s *sacRepositoryStub) MarkSacDocumentsSynced(context.Context, domaine.UserID) (int64, error) {
	s.calls++
	return s.syncCount, nil
}

func (s *sacRepositoryStub) GetSacDocumentFile(
	context.Context,
	domaine.UserID,
	string,
) (SacFileReference, error) {
	s.calls++
	return s.fileRef, s.fileErr
}

func (s *sacRepositoryStub) GetStudentChapterDocumentFile(
	context.Context,
	domaine.UserID,
	string,
	string,
) (SacFileReference, error) {
	s.calls++
	return s.studentFileRef, s.studentFileErr
}

func (s *sacRepositoryStub) ListStudentClassDocuments(
	_ context.Context,
	_ domaine.UserID,
	_ string,
) ([]StudentClassDocument, error) {
	s.calls++
	return s.classDocuments, nil
}

func (s *sacRepositoryStub) GetStudentClassDocumentFile(
	_ context.Context,
	_ domaine.UserID,
	_ string,
	_ string,
) (SacFileReference, error) {
	s.calls++
	return s.classDocumentFileRef, s.classDocumentFileErr
}

func (s *sacRepositoryStub) ListTeacherClassSacDocumentIDs(
	_ context.Context,
	_ domaine.UserID,
	classID string,
) ([]string, error) {
	s.classCheckCount++
	s.classCheckID = classID
	return s.classIDs, s.classCheckErr
}

func (s *sacRepositoryStub) ReplaceTeacherClassSacDocuments(
	context.Context,
	domaine.UserID,
	string,
	[]string,
) error {
	return nil
}

func (s *sacRepositoryStub) ReplaceTeacherClassSubjectSacDocumentIDs(
	context.Context,
	domaine.UserID,
	string,
	string,
	[]string,
) error {
	return nil
}

func (s *sacRepositoryStub) ListSacPlaylists(context.Context, domaine.UserID) ([]SacPlaylist, error) {
	s.calls++
	return s.playlists, nil
}

func (s *sacRepositoryStub) CreateSacPlaylist(_ context.Context, _ domaine.UserID, name string) (SacPlaylist, error) {
	s.calls++
	return SacPlaylist{ID: "playlist-id", Name: name}, nil
}

func (s *sacRepositoryStub) RenameSacPlaylist(context.Context, domaine.UserID, string, string) error {
	s.calls++
	return nil
}

func (s *sacRepositoryStub) DeleteSacPlaylist(context.Context, domaine.UserID, string) error {
	s.calls++
	return nil
}

func (s *sacRepositoryStub) ReplaceSacPlaylistDocuments(context.Context, domaine.UserID, string, []string) error {
	s.calls++
	return nil
}

type sacStorageStub struct {
	enregistre  int
	supprime    int
	cle         string
	err         error
	signedURL   string
	errorsOnDel error
}

func (s *sacStorageStub) Enregistrer(_ context.Context, fichier stockage.Fichier, contenu io.Reader) error {
	s.enregistre++
	s.cle = fichier.Cle
	_, _ = io.Copy(io.Discard, contenu)
	return s.err
}

func (s *sacStorageStub) Ouvrir(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("non utilisé")
}

func (s *sacStorageStub) Supprimer(context.Context, string) error {
	s.supprime++
	return s.errorsOnDel
}

func (s *sacStorageStub) URLTemporaire(context.Context, string, time.Duration) (string, error) {
	return s.signedURL, nil
}

func nouveauSacService(t *testing.T, repository *sacRepositoryStub, magasin stockage.Stockage) *SacService {
	t.Helper()
	service, err := NewSacService(
		repository,
		repository,
		magasin,
		nil,
		"sac",
		"emplois_du_temps",
		time.Hour,
		1<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestSacServiceCreatesNoteWithoutStorage(t *testing.T) {
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, nil)

	document, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{Title: "  Chap. 4  ", Kind: " cours ", Content: "  définitions  "},
	)
	if err != nil {
		t.Fatalf("Create() erreur inattendue: %v", err)
	}
	if document.ID != sacDocumentID || repository.createdFile {
		t.Fatalf("création inattendue: %+v %+v", document, repository)
	}
	if repository.createdInput.Title != "Chap. 4" || repository.createdInput.Kind != "cours" {
		t.Fatalf("champs non normalisés: %+v", repository.createdInput)
	}
	if repository.createdInput.Content != "définitions" {
		t.Fatalf("contenu non normalisé: %q", repository.createdInput.Content)
	}
}

func TestSacServiceUploadsFileUnderTeacherPrefix(t *testing.T) {
	repository := &sacRepositoryStub{}
	magasin := &sacStorageStub{}
	service := nouveauSacService(t, repository, magasin)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Annales",
			Kind:     "exercice",
			FileName: "Annales #1?.pdf",
			MimeType: "application/pdf",
			Size:     8,
			Contenu:  strings.NewReader("%PDF-1.4"),
		},
	)
	if err != nil {
		t.Fatalf("Create() erreur inattendue: %v", err)
	}
	if magasin.enregistre != 1 || repository.createdFile != true {
		t.Fatalf("envoi manquant: stockage=%d fichier=%v", magasin.enregistre, repository.createdFile)
	}
	if !strings.HasPrefix(magasin.cle, "teachers/"+testUserID+"/") {
		t.Fatalf("clé de stockage inattendue: %q", magasin.cle)
	}
	prefixe := "teachers/" + testUserID + "/"
	if !uuidPattern.MatchString(strings.TrimPrefix(magasin.cle, prefixe)) {
		t.Fatalf("clé de stockage non opaque: %q", magasin.cle)
	}
	if repository.createdInput.FileName != "Annales #1?.pdf" {
		t.Fatalf("nom original non conservé: %q", repository.createdInput.FileName)
	}
	if repository.createdKey != magasin.cle {
		t.Fatalf("clé transmise au repository = %q", repository.createdKey)
	}
	if repository.createdBucket != "sac" {
		t.Fatalf("bucket utilisé = %q", repository.createdBucket)
	}
}

func TestSacServiceUploadsClassSetupFileToDedicatedBucket(t *testing.T) {
	repository := &sacRepositoryStub{}
	sacStorage := &sacStorageStub{}
	classStorage := &sacStorageStub{}
	service, err := NewSacService(
		repository,
		repository,
		sacStorage,
		classStorage,
		"sac",
		"emplois_du_temps",
		time.Hour,
		1<<20,
	)
	if err != nil {
		t.Fatal(err)
	}
	classID := "d1b2c3d4-e5f6-4711-8910-111213141516"

	_, err = service.CreateClassSetupDocument(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		classID,
		SacDocumentInput{
			Title:    "Emploi.pdf",
			Kind:     "cours",
			FileName: "Emploi.pdf",
			MimeType: "application/pdf",
			Size:     4,
			Contenu:  strings.NewReader("%PDF"),
		},
	)
	if err != nil {
		t.Fatalf("CreateClassSetupDocument() erreur inattendue: %v", err)
	}
	if repository.classCheckCount != 1 || repository.classCheckID != classID {
		t.Fatalf("classe non vérifiée: appels=%d id=%q", repository.classCheckCount, repository.classCheckID)
	}
	if repository.createdBucket != "emplois_du_temps" || repository.createdInput.ClassID != classID {
		t.Fatalf("référence de stockage inattendue: bucket=%q classe=%q", repository.createdBucket, repository.createdInput.ClassID)
	}
	if classStorage.enregistre != 1 || sacStorage.enregistre != 0 {
		t.Fatalf("stockage classe=%d sac=%d", classStorage.enregistre, sacStorage.enregistre)
	}
}

func TestSacServiceRejectsFileWithoutStorage(t *testing.T) {
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, nil)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Annales",
			Kind:     "exercice",
			FileName: "annales.pdf",
			Size:     4,
			Contenu:  strings.NewReader("test"),
		},
	)
	if !errors.Is(err, ErrSacStorageUnavailable) || repository.calls != 0 {
		t.Fatalf("erreur = %v appels = %d", err, repository.calls)
	}
}

func TestSacServiceRejectsInvalidDocumentAndOversizedFile(t *testing.T) {
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, &sacStorageStub{})

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{Title: "  ", Kind: "cours"},
	)
	if !errors.Is(err, ErrInvalidSacDocument) {
		t.Fatalf("titre vide accepté: %v", err)
	}

	_, err = service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{Title: "Annales", Kind: "exercice"},
	)
	if err != nil {
		t.Fatalf("note sans fichier refusée: %v", err)
	}

	_, err = service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Annales",
			Kind:     "exercice",
			FileName: "annales.pdf",
			Size:     2 << 20,
			Contenu:  strings.NewReader("test"),
		},
	)
	if !errors.Is(err, ErrSacFileRejected) {
		t.Fatalf("fichier trop gros accepté: %v", err)
	}
}

func TestSacServiceTranslatesStorageMimeRefusal(t *testing.T) {
	repository := &sacRepositoryStub{}
	magasin := &sacStorageStub{err: fmt.Errorf("%w: statut 400", stockage.ErrTypeMIMERefuse)}
	service := nouveauSacService(t, repository, magasin)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Inventaire",
			Kind:     "exercice",
			FileName: "inventaire.xlsx",
			MimeType: "application/octet-stream",
			Size:     8,
			Contenu:  strings.NewReader("contenu"),
		},
	)
	if !errors.Is(err, ErrSacTypeMIMERefuse) {
		t.Fatalf("erreur = %v, attendue refus de type MIME", err)
	}
	if repository.createdFile {
		t.Fatal("aucun document ne doit être enregistré après un refus de type MIME")
	}
}

func TestSacServiceTranslatesStorageSizeRefusal(t *testing.T) {
	repository := &sacRepositoryStub{}
	magasin := &sacStorageStub{err: fmt.Errorf("%w: statut 413", stockage.ErrFichierTropVolumineux)}
	service := nouveauSacService(t, repository, magasin)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Annales",
			Kind:     "exercice",
			FileName: "annales.pdf",
			MimeType: "application/pdf",
			Size:     8,
			Contenu:  strings.NewReader("%PDF-1.4"),
		},
	)
	if !errors.Is(err, ErrSacFileRejected) {
		t.Fatalf("erreur = %v, attendue fichier refusé", err)
	}
}

func TestSacServiceCompensatesWhenDatabaseFails(t *testing.T) {
	repository := &sacRepositoryStub{createErr: errors.New("panne base")}
	magasin := &sacStorageStub{}
	service := nouveauSacService(t, repository, magasin)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Annales",
			Kind:     "exercice",
			FileName: "annales.pdf",
			Size:     4,
			Contenu:  strings.NewReader("test"),
		},
	)
	if !errors.Is(err, ErrSacDocumentDatabaseWrite) || magasin.supprime != 1 {
		t.Fatalf("erreur = %v suppressions = %d", err, magasin.supprime)
	}
}

func TestSacServiceClassifiesStorageWriteFailure(t *testing.T) {
	storageErr := errors.New("stockage indisponible")
	magasin := &sacStorageStub{err: storageErr}
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, magasin)

	_, err := service.Create(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		SacDocumentInput{
			Title:    "Capture",
			Kind:     "cours",
			FileName: "capture.png",
			MimeType: "image/png",
			Size:     4,
			Contenu:  strings.NewReader("PNG!"),
		},
	)
	if !errors.Is(err, ErrSacFileStorageWrite) ||
		!errors.Is(err, storageErr) ||
		repository.calls != 0 {
		t.Fatalf("échec de stockage mal classé: erreur=%v appels=%d", err, repository.calls)
	}
}

func TestSacServiceRejectsStudent(t *testing.T) {
	service := nouveauSacService(t, &sacRepositoryStub{}, nil)
	_, _, err := service.List(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
	)
	if !errors.Is(err, ErrTeacherRoleRequired) {
		t.Fatalf("rôle accepté à tort: %v", err)
	}
}

func TestSacServiceReturnsSignedLink(t *testing.T) {
	repository := &sacRepositoryStub{
		fileRef: SacFileReference{Bucket: "sac", Key: "teachers/u1/doc/fichier.pdf"},
	}
	magasin := &sacStorageStub{signedURL: "https://exemple.test/lien"}
	service := nouveauSacService(t, repository, magasin)

	lien, expire, err := service.FileLink(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sacDocumentID,
	)
	if err != nil {
		t.Fatalf("FileLink() erreur inattendue: %v", err)
	}
	if lien != "https://exemple.test/lien" || !expire.After(time.Now()) {
		t.Fatalf("lien = %q expire = %s", lien, expire)
	}
}

func TestSacServiceReturnsChapterDocumentLinkForActiveStudent(t *testing.T) {
	repository := &sacRepositoryStub{
		studentFileRef: SacFileReference{
			Bucket: "sac",
			Key:    "teachers/u1/doc/fichier.pdf",
		},
	}
	magasin := &sacStorageStub{signedURL: "https://exemple.test/lien"}
	service := nouveauSacService(t, repository, magasin)

	link, expiresAt, err := service.StudentChapterDocumentLink(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		sacDocumentID,
		sacDocumentID,
	)
	if err != nil {
		t.Fatalf("StudentChapterDocumentLink() erreur inattendue: %v", err)
	}
	if link != magasin.signedURL || !expiresAt.After(time.Now()) {
		t.Fatalf("lien=%q expiration=%s", link, expiresAt)
	}
}

func TestSacServiceRejectsTeacherForStudentChapterDocumentLink(t *testing.T) {
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, &sacStorageStub{})

	_, _, err := service.StudentChapterDocumentLink(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sacDocumentID,
		sacDocumentID,
	)
	if !errors.Is(err, ErrStudentRoleRequired) || repository.calls != 0 {
		t.Fatalf("accès non-élève accepté: erreur=%v appels=%d", err, repository.calls)
	}
}

func TestSacServiceListsClassDocumentsForStudent(t *testing.T) {
	expected := []StudentClassDocument{{ID: sacDocumentID, Title: "Cours partagé"}}
	repository := &sacRepositoryStub{classDocuments: expected}
	service := nouveauSacService(t, repository, nil)

	documents, err := service.StudentClassDocuments(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		sacDocumentID,
	)
	if err != nil {
		t.Fatalf("StudentClassDocuments() erreur inattendue: %v", err)
	}
	if len(documents) != 1 || documents[0].Title != expected[0].Title {
		t.Fatalf("documents inattendus: %+v", documents)
	}
	if repository.calls != 1 {
		t.Fatalf("nombre d'appels au dépôt inattendu: %d", repository.calls)
	}
}

func TestSacServiceRejectsUnauthorizedClassDocumentReads(t *testing.T) {
	repository := &sacRepositoryStub{}
	service := nouveauSacService(t, repository, nil)

	if _, err := service.StudentClassDocuments(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sacDocumentID,
	); !errors.Is(err, ErrStudentRoleRequired) {
		t.Fatalf("le rôle professeur doit être refusé, erreur=%v", err)
	}
	if _, err := service.StudentClassDocuments(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		"invalid",
	); !errors.Is(err, ErrSacDocumentNotFound) {
		t.Fatalf("l'identifiant matière invalide doit être refusé, erreur=%v", err)
	}
	if repository.calls != 0 {
		t.Fatalf("le dépôt ne doit pas être appelé pour les requêtes refusées, appels=%d", repository.calls)
	}
}

func TestSacServiceCreatesTemporaryLinkForSharedClassDocument(t *testing.T) {
	repository := &sacRepositoryStub{
		classDocumentFileRef: SacFileReference{Bucket: "sac", Key: "teacher/document.pdf"},
	}
	magasin := &sacStorageStub{signedURL: "https://exemple.test/document.pdf"}
	service := nouveauSacService(t, repository, magasin)

	link, expiresAt, err := service.StudentClassDocumentLink(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleStudent),
		sacDocumentID,
		sacDocumentID,
	)
	if err != nil {
		t.Fatalf("StudentClassDocumentLink() erreur inattendue: %v", err)
	}
	if link != magasin.signedURL || !expiresAt.After(time.Now()) {
		t.Fatalf("lien=%q expiration=%s", link, expiresAt)
	}
}

func TestSacServiceSignsClassSetupFileFromDedicatedBucket(t *testing.T) {
	repository := &sacRepositoryStub{
		fileRef: SacFileReference{
			Bucket: "emplois_du_temps",
			Key:    "teachers/u1/doc/fichier.pdf",
		},
	}
	classStorage := &sacStorageStub{signedURL: "https://classe.example.test/lien"}
	service, err := NewSacService(
		repository,
		repository,
		&sacStorageStub{},
		classStorage,
		"sac",
		"emplois_du_temps",
		time.Hour,
		1<<20,
	)
	if err != nil {
		t.Fatal(err)
	}

	link, _, err := service.FileLink(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sacDocumentID,
	)
	if err != nil || link != classStorage.signedURL {
		t.Fatalf("lien=%q erreur=%v", link, err)
	}
}

func TestSacServiceDeleteRemovesStoredFile(t *testing.T) {
	repository := &sacRepositoryStub{
		deletedFile: SacFileReference{Bucket: "sac", Key: "teachers/u1/doc/fichier.pdf"},
	}
	magasin := &sacStorageStub{}
	service := nouveauSacService(t, repository, magasin)

	if err := service.Delete(
		context.Background(),
		authenticatedPrincipal(testUserID, domaine.RoleTeacher),
		sacDocumentID,
	); err != nil {
		t.Fatalf("Delete() erreur inattendue: %v", err)
	}
	if magasin.supprime != 1 {
		t.Fatalf("fichier non supprimé: %d", magasin.supprime)
	}
}
