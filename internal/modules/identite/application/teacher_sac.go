package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/amarie/likomi-one-backend/internal/commun/identifiants"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

var (
	ErrInvalidSacDocument       = errors.New("les informations du document sont invalides")
	ErrSacDocumentNotFound      = errors.New("le document est introuvable")
	ErrSacStorageUnavailable    = errors.New("le stockage des fichiers n'est pas configuré")
	ErrSacFileStorageWrite      = errors.New("l'envoi du fichier au stockage a échoué")
	ErrSacDocumentDatabaseWrite = errors.New("l'enregistrement du document en base a échoué")
	ErrInvalidSacPlaylist       = errors.New("les informations de la playlist sont invalides")
	ErrSacPlaylistNotFound      = errors.New("la playlist est introuvable")
	ErrSacPlaylistExists        = errors.New("une playlist porte déjà ce nom")
	ErrSacFileRejected          = errors.New("le fichier est refusé")
	ErrSacTypeMIMERefuse        = errors.New("ce format de fichier n'est pas accepté")
)

const (
	maxSacTitleLength   = 200
	maxSacContentLength = 20000
	maxSacSummaryLength = 4000
	maxSacFileName      = 180
	maxSacPlaylistName  = 80
	maxSacPlaylistItems = 200
)

// SacKinds énumère les deux types de documents acceptés par le sac.
var SacKinds = map[string]bool{
	"cours":    true,
	"exercice": true,
}

// SacDocument est un élément du sac : un cours ou un exercice, avec son texte,
// son résumé, et éventuellement un fichier stocké dans le bucket privé.
type SacDocument struct {
	ID        string
	Title     string
	Kind      string
	Content   string
	Summary   string
	ClassName string
	FileName  string
	MimeType  string
	SizeBytes int64
	Synced    bool
	CreatedAt time.Time
}

// SacDocumentInput décrit le document à créer.
type SacDocumentInput struct {
	Title    string
	Kind     string
	ClassID  string
	Content  string
	Summary  string
	FileName string
	MimeType string
	Size     int64
	Contenu  io.Reader
}

// SacPlaylist regroupe des documents du sac, dans un ordre choisi.
type SacPlaylist struct {
	ID          string
	Name        string
	DocumentIDs []string
}

type SacFileReference struct {
	Bucket string
	Key    string
}

type StudentClassDocument struct {
	ID        string
	Title     string
	Content   string
	Summary   string
	FileName  string
	MimeType  string
	SizeBytes int64
}

type SacRepository interface {
	ListSacDocuments(context.Context, domaine.UserID) ([]SacDocument, error)
	CreateSacDocument(
		context.Context,
		domaine.UserID,
		SacDocumentInput,
		string,
		string,
		bool,
	) (SacDocument, error)
	UpdateSacDocumentText(context.Context, domaine.UserID, string, string, string) error
	DeleteSacDocument(context.Context, domaine.UserID, string) (SacFileReference, error)
	MarkSacDocumentsSynced(context.Context, domaine.UserID) (int64, error)
	GetSacDocumentFile(context.Context, domaine.UserID, string) (SacFileReference, error)
	GetStudentChapterDocumentFile(
		context.Context,
		domaine.UserID,
		string,
		string,
	) (SacFileReference, error)
	ListStudentClassDocuments(
		context.Context,
		domaine.UserID,
		string,
	) ([]StudentClassDocument, error)
	GetStudentClassDocumentFile(
		context.Context,
		domaine.UserID,
		string,
		string,
	) (SacFileReference, error)

	ListSacPlaylists(context.Context, domaine.UserID) ([]SacPlaylist, error)
	CreateSacPlaylist(context.Context, domaine.UserID, string) (SacPlaylist, error)
	RenameSacPlaylist(context.Context, domaine.UserID, string, string) error
	DeleteSacPlaylist(context.Context, domaine.UserID, string) error
	ReplaceSacPlaylistDocuments(context.Context, domaine.UserID, string, []string) error
}

type ClassSacDocumentsRepository interface {
	ListTeacherClassSacDocumentIDs(context.Context, domaine.UserID, string) ([]string, error)
	ReplaceTeacherClassSacDocuments(
		context.Context,
		domaine.UserID,
		string,
		[]string,
	) error
	ReplaceTeacherClassSubjectSacDocumentIDs(
		context.Context,
		domaine.UserID,
		string,
		string,
		[]string,
	) error
}

type ClassSacDocumentsService struct {
	repository ClassSacDocumentsRepository
}

func NewClassSacDocumentsService(repository ClassSacDocumentsRepository) (*ClassSacDocumentsService, error) {
	if repository == nil {
		return nil, errors.New("le repository des documents de classe est requis")
	}
	return &ClassSacDocumentsService{repository: repository}, nil
}

func (s *ClassSacDocumentsService) List(
	ctx context.Context,
	principal Principal,
	classID string,
) ([]string, error) {
	if err := verifierProfesseur(principal); err != nil {
		return nil, err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return nil, ErrInvalidSacDocument
	}
	documentIDs, err := s.repository.ListTeacherClassSacDocumentIDs(ctx, principal.UserID(), classID)
	if err != nil {
		return nil, err
	}
	if documentIDs == nil {
		documentIDs = []string{}
	}
	return documentIDs, nil
}

func (s *ClassSacDocumentsService) Replace(
	ctx context.Context,
	principal Principal,
	classID string,
	documentIDs []string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) || len(documentIDs) > maxSacPlaylistItems {
		return ErrInvalidSacDocument
	}
	normalized := make([]string, 0, len(documentIDs))
	seen := make(map[string]struct{}, len(documentIDs))
	for _, documentID := range documentIDs {
		documentID = strings.ToLower(strings.TrimSpace(documentID))
		if !uuidPattern.MatchString(documentID) {
			return ErrInvalidSacDocument
		}
		if _, exists := seen[documentID]; exists {
			return ErrInvalidSacDocument
		}
		seen[documentID] = struct{}{}
		normalized = append(normalized, documentID)
	}
	return s.repository.ReplaceTeacherClassSacDocuments(
		ctx,
		principal.UserID(),
		classID,
		normalized,
	)
}

func (s *ClassSacDocumentsService) ReplaceSubject(
	ctx context.Context,
	principal Principal,
	classID, subjectID string,
	documentIDs []string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	classID = strings.TrimSpace(classID)
	subjectID = strings.TrimSpace(subjectID)
	if !uuidPattern.MatchString(classID) ||
		!uuidPattern.MatchString(subjectID) ||
		len(documentIDs) > maxSacPlaylistItems {
		return ErrInvalidSacDocument
	}
	normalized := make([]string, 0, len(documentIDs))
	seen := make(map[string]struct{}, len(documentIDs))
	for _, documentID := range documentIDs {
		documentID = strings.ToLower(strings.TrimSpace(documentID))
		if !uuidPattern.MatchString(documentID) {
			return ErrInvalidSacDocument
		}
		if _, exists := seen[documentID]; exists {
			return ErrInvalidSacDocument
		}
		seen[documentID] = struct{}{}
		normalized = append(normalized, documentID)
	}
	return s.repository.ReplaceTeacherClassSubjectSacDocumentIDs(
		ctx,
		principal.UserID(),
		classID,
		subjectID,
		normalized,
	)
}

// SacService regroupe la lecture et l'écriture du sac d'un professeur.
type SacService struct {
	repository     SacRepository
	classDocuments ClassSacDocumentsRepository
	stockage       stockage.Stockage
	stockageClasse stockage.Stockage
	bucketSac      string
	bucketClasse   string
	lienDuree      time.Duration
	tailleMax      int64
}

func NewSacService(
	repository SacRepository,
	classDocuments ClassSacDocumentsRepository,
	magasinSac stockage.Stockage,
	magasinClasse stockage.Stockage,
	bucketSac string,
	bucketClasse string,
	lienDuree time.Duration,
	tailleMax int64,
) (*SacService, error) {
	if repository == nil {
		return nil, errors.New("le repository du sac est requis")
	}
	if classDocuments == nil {
		return nil, errors.New("le repository des documents de classe est requis")
	}
	bucketSac = strings.TrimSpace(bucketSac)
	if bucketSac == "" {
		bucketSac = "sac"
	}
	bucketClasse = strings.TrimSpace(bucketClasse)
	if bucketClasse == "" {
		bucketClasse = "emplois_du_temps"
	}
	if bucketClasse == bucketSac {
		return nil, errors.New("les buckets du sac et des fichiers de classe doivent être distincts")
	}
	if lienDuree <= 0 {
		lienDuree = time.Hour
	}
	if tailleMax <= 0 {
		tailleMax = 20 << 20
	}
	return &SacService{
		repository:     repository,
		classDocuments: classDocuments,
		stockage:       magasinSac,
		stockageClasse: magasinClasse,
		bucketSac:      bucketSac,
		bucketClasse:   bucketClasse,
		lienDuree:      lienDuree,
		tailleMax:      tailleMax,
	}, nil
}

func (s *SacService) UploadLimit() int64 { return s.tailleMax }

func (s *SacService) List(ctx context.Context, principal Principal) ([]SacDocument, []SacPlaylist, error) {
	if err := verifierProfesseur(principal); err != nil {
		return nil, nil, err
	}
	documents, err := s.repository.ListSacDocuments(ctx, principal.UserID())
	if err != nil {
		return nil, nil, err
	}
	playlists, err := s.repository.ListSacPlaylists(ctx, principal.UserID())
	if err != nil {
		return nil, nil, err
	}
	if documents == nil {
		documents = []SacDocument{}
	}
	if playlists == nil {
		playlists = []SacPlaylist{}
	}
	return documents, playlists, nil
}

func (s *SacService) Create(
	ctx context.Context,
	principal Principal,
	input SacDocumentInput,
) (SacDocument, error) {
	return s.create(ctx, principal, input, s.stockage, s.bucketSac)
}

func (s *SacService) CreateClassSetupDocument(
	ctx context.Context,
	principal Principal,
	classID string,
	input SacDocumentInput,
) (SacDocument, error) {
	if err := verifierProfesseur(principal); err != nil {
		return SacDocument{}, err
	}
	classID = strings.TrimSpace(classID)
	if !uuidPattern.MatchString(classID) {
		return SacDocument{}, ErrInvalidSacDocument
	}
	if _, err := s.classDocuments.ListTeacherClassSacDocumentIDs(
		ctx,
		principal.UserID(),
		classID,
	); err != nil {
		return SacDocument{}, err
	}
	input.ClassID = classID
	return s.create(ctx, principal, input, s.stockageClasse, s.bucketClasse)
}

func (s *SacService) create(
	ctx context.Context,
	principal Principal,
	input SacDocumentInput,
	magasin stockage.Stockage,
	bucket string,
) (SacDocument, error) {
	if err := verifierProfesseur(principal); err != nil {
		return SacDocument{}, err
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Kind = strings.TrimSpace(input.Kind)
	input.ClassID = strings.TrimSpace(input.ClassID)
	input.Content = strings.TrimSpace(input.Content)
	input.Summary = strings.TrimSpace(input.Summary)
	input.FileName = strings.TrimSpace(input.FileName)
	input.MimeType = strings.TrimSpace(input.MimeType)
	if !longueurValide(input.Title, 1, maxSacTitleLength) ||
		!SacKinds[input.Kind] ||
		(input.ClassID != "" && !uuidPattern.MatchString(input.ClassID)) ||
		utf8.RuneCountInString(input.Content) > maxSacContentLength ||
		utf8.RuneCountInString(input.Summary) > maxSacSummaryLength {
		return SacDocument{}, ErrInvalidSacDocument
	}

	hasFile := input.Contenu != nil
	if hasFile {
		if input.FileName == "" || input.Size <= 0 || input.Size > s.tailleMax {
			return SacDocument{}, ErrSacFileRejected
		}
		if utf8.RuneCountInString(input.FileName) > maxSacFileName {
			return SacDocument{}, ErrSacFileRejected
		}
		if input.MimeType == "" {
			input.MimeType = "application/octet-stream"
		}
	}

	cle := ""
	if hasFile {
		if magasin == nil {
			return SacDocument{}, ErrSacStorageUnavailable
		}
		identifiant, err := identifiants.NouveauUUID()
		if err != nil {
			return SacDocument{}, fmt.Errorf("préparer le nom du fichier: %w", err)
		}
		cle = path.Join(
			"teachers",
			principal.UserID().String(),
			formaterUUID(identifiant),
		)
		err = magasin.Enregistrer(ctx, stockage.Fichier{
			Cle:          cle,
			Nom:          input.FileName,
			TypeMIME:     input.MimeType,
			TailleOctets: input.Size,
		}, input.Contenu)
		if err != nil {
			// Un refus de type MIME vient du bucket : c'est le fichier qui est en
			// cause, pas le serveur. Le professeur doit pouvoir le comprendre.
			if errors.Is(err, stockage.ErrTypeMIMERefuse) {
				return SacDocument{}, ErrSacTypeMIMERefuse
			}
			if errors.Is(err, stockage.ErrFichierTropVolumineux) {
				return SacDocument{}, ErrSacFileRejected
			}
			return SacDocument{}, fmt.Errorf(
				"envoyer le fichier: %w: %w",
				ErrSacFileStorageWrite,
				err,
			)
		}
	}

	document, err := s.repository.CreateSacDocument(
		ctx,
		principal.UserID(),
		input,
		bucket,
		cle,
		hasFile,
	)
	if err != nil {
		if hasFile {
			_ = magasin.Supprimer(ctx, cle)
		}
		return SacDocument{}, fmt.Errorf(
			"enregistrer le document du sac: %w: %w",
			ErrSacDocumentDatabaseWrite,
			err,
		)
	}
	return document, nil
}

func (s *SacService) UpdateText(
	ctx context.Context,
	principal Principal,
	documentID, content, summary string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	documentID = strings.TrimSpace(documentID)
	content = strings.TrimSpace(content)
	summary = strings.TrimSpace(summary)
	if !uuidPattern.MatchString(documentID) {
		return ErrSacDocumentNotFound
	}
	if utf8.RuneCountInString(content) > maxSacContentLength ||
		utf8.RuneCountInString(summary) > maxSacSummaryLength {
		return ErrInvalidSacDocument
	}
	return s.repository.UpdateSacDocumentText(ctx, principal.UserID(), documentID, content, summary)
}

func (s *SacService) Delete(ctx context.Context, principal Principal, documentID string) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	documentID = strings.TrimSpace(documentID)
	if !uuidPattern.MatchString(documentID) {
		return ErrSacDocumentNotFound
	}
	fichier, err := s.repository.DeleteSacDocument(ctx, principal.UserID(), documentID)
	if err != nil {
		return err
	}
	if fichier.Key != "" {
		// Le fichier n'est plus référencé : une suppression manquée ne bloque pas.
		magasin, ok := s.storageFor(fichier.Bucket)
		if !ok {
			return fmt.Errorf("le bucket %q du fichier n'est pas configuré", fichier.Bucket)
		}
		if magasin != nil {
			_ = magasin.Supprimer(ctx, fichier.Key)
		}
	}
	return nil
}

func (s *SacService) Sync(ctx context.Context, principal Principal) (int64, error) {
	if err := verifierProfesseur(principal); err != nil {
		return 0, err
	}
	return s.repository.MarkSacDocumentsSynced(ctx, principal.UserID())
}

func (s *SacService) FileLink(ctx context.Context, principal Principal, documentID string) (string, time.Time, error) {
	if err := verifierProfesseur(principal); err != nil {
		return "", time.Time{}, err
	}
	documentID = strings.TrimSpace(documentID)
	if !uuidPattern.MatchString(documentID) {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	fichier, err := s.repository.GetSacDocumentFile(ctx, principal.UserID(), documentID)
	if err != nil {
		return "", time.Time{}, err
	}
	if fichier.Key == "" {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	magasin, ok := s.storageFor(fichier.Bucket)
	if !ok {
		return "", time.Time{}, fmt.Errorf("le bucket %q du fichier n'est pas configuré", fichier.Bucket)
	}
	if magasin == nil {
		return "", time.Time{}, ErrSacStorageUnavailable
	}
	expire := time.Now().Add(s.lienDuree)
	lien, err := magasin.URLTemporaire(ctx, fichier.Key, s.lienDuree)
	if err != nil {
		return "", time.Time{}, err
	}
	return lien, expire, nil
}

func (s *SacService) StudentChapterDocumentLink(
	ctx context.Context,
	principal Principal,
	chapterID string,
	documentID string,
) (string, time.Time, error) {
	if !principal.IsAuthenticated() {
		return "", time.Time{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return "", time.Time{}, ErrStudentRoleRequired
	}
	chapterID = strings.TrimSpace(chapterID)
	documentID = strings.TrimSpace(documentID)
	if !uuidPattern.MatchString(chapterID) || !uuidPattern.MatchString(documentID) {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	fichier, err := s.repository.GetStudentChapterDocumentFile(
		ctx,
		principal.UserID(),
		chapterID,
		documentID,
	)
	if err != nil {
		return "", time.Time{}, err
	}
	if fichier.Key == "" {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	magasin, ok := s.storageFor(fichier.Bucket)
	if !ok {
		return "", time.Time{}, fmt.Errorf("le bucket %q du fichier n'est pas configuré", fichier.Bucket)
	}
	if magasin == nil {
		return "", time.Time{}, ErrSacStorageUnavailable
	}
	expire := time.Now().Add(s.lienDuree)
	lien, err := magasin.URLTemporaire(ctx, fichier.Key, s.lienDuree)
	if err != nil {
		return "", time.Time{}, err
	}
	return lien, expire, nil
}

func (s *SacService) StudentClassDocuments(
	ctx context.Context,
	principal Principal,
	subjectID string,
) ([]StudentClassDocument, error) {
	if !principal.IsAuthenticated() {
		return nil, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return nil, ErrStudentRoleRequired
	}
	subjectID = strings.TrimSpace(subjectID)
	if !uuidPattern.MatchString(subjectID) {
		return nil, ErrSacDocumentNotFound
	}
	documents, err := s.repository.ListStudentClassDocuments(
		ctx,
		principal.UserID(),
		subjectID,
	)
	if err != nil {
		return nil, err
	}
	if documents == nil {
		documents = []StudentClassDocument{}
	}
	return documents, nil
}

func (s *SacService) StudentClassDocumentLink(
	ctx context.Context,
	principal Principal,
	subjectID string,
	documentID string,
) (string, time.Time, error) {
	if !principal.IsAuthenticated() {
		return "", time.Time{}, ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleStudent) {
		return "", time.Time{}, ErrStudentRoleRequired
	}
	subjectID = strings.TrimSpace(subjectID)
	documentID = strings.TrimSpace(documentID)
	if !uuidPattern.MatchString(subjectID) || !uuidPattern.MatchString(documentID) {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	fichier, err := s.repository.GetStudentClassDocumentFile(
		ctx,
		principal.UserID(),
		subjectID,
		documentID,
	)
	if err != nil {
		return "", time.Time{}, err
	}
	if fichier.Key == "" {
		return "", time.Time{}, ErrSacDocumentNotFound
	}
	magasin, ok := s.storageFor(fichier.Bucket)
	if !ok {
		return "", time.Time{}, fmt.Errorf("le bucket %q du fichier n'est pas configuré", fichier.Bucket)
	}
	if magasin == nil {
		return "", time.Time{}, ErrSacStorageUnavailable
	}
	expire := time.Now().Add(s.lienDuree)
	lien, err := magasin.URLTemporaire(ctx, fichier.Key, s.lienDuree)
	if err != nil {
		return "", time.Time{}, err
	}
	return lien, expire, nil
}

func (s *SacService) storageFor(bucket string) (stockage.Stockage, bool) {
	switch bucket {
	case s.bucketSac:
		return s.stockage, true
	case s.bucketClasse:
		return s.stockageClasse, true
	default:
		return nil, false
	}
}

func (s *SacService) CreatePlaylist(ctx context.Context, principal Principal, name string) (SacPlaylist, error) {
	if err := verifierProfesseur(principal); err != nil {
		return SacPlaylist{}, err
	}
	name = strings.TrimSpace(name)
	if !longueurValide(name, 1, maxSacPlaylistName) {
		return SacPlaylist{}, ErrInvalidSacPlaylist
	}
	return s.repository.CreateSacPlaylist(ctx, principal.UserID(), name)
}

func (s *SacService) RenamePlaylist(
	ctx context.Context,
	principal Principal,
	playlistID, name string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	playlistID = strings.TrimSpace(playlistID)
	name = strings.TrimSpace(name)
	if !uuidPattern.MatchString(playlistID) {
		return ErrSacPlaylistNotFound
	}
	if !longueurValide(name, 1, maxSacPlaylistName) {
		return ErrInvalidSacPlaylist
	}
	return s.repository.RenameSacPlaylist(ctx, principal.UserID(), playlistID, name)
}

func (s *SacService) DeletePlaylist(ctx context.Context, principal Principal, playlistID string) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	playlistID = strings.TrimSpace(playlistID)
	if !uuidPattern.MatchString(playlistID) {
		return ErrSacPlaylistNotFound
	}
	return s.repository.DeleteSacPlaylist(ctx, principal.UserID(), playlistID)
}

func (s *SacService) SetPlaylistDocuments(
	ctx context.Context,
	principal Principal,
	playlistID string,
	documentIDs []string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	playlistID = strings.TrimSpace(playlistID)
	if !uuidPattern.MatchString(playlistID) {
		return ErrSacPlaylistNotFound
	}
	if len(documentIDs) > maxSacPlaylistItems {
		return ErrInvalidSacPlaylist
	}
	propres := make([]string, 0, len(documentIDs))
	for _, documentID := range documentIDs {
		documentID = strings.TrimSpace(documentID)
		if !uuidPattern.MatchString(documentID) {
			return ErrInvalidSacPlaylist
		}
		propres = append(propres, documentID)
	}
	return s.repository.ReplaceSacPlaylistDocuments(ctx, principal.UserID(), playlistID, propres)
}

func verifierProfesseur(principal Principal) error {
	if !principal.IsAuthenticated() {
		return ErrUnauthenticated
	}
	if !principal.HasRole(domaine.RoleTeacher) {
		return ErrTeacherRoleRequired
	}
	return nil
}

func formaterUUID(value [16]byte) string {
	const hex = "0123456789abcdef"
	buffer := make([]byte, 0, 36)
	for index, current := range value {
		if index == 4 || index == 6 || index == 8 || index == 10 {
			buffer = append(buffer, '-')
		}
		buffer = append(buffer, hex[current>>4], hex[current&0x0f])
	}
	return string(buffer)
}

func nomStockage(nom string) string {
	nom = strings.TrimSpace(nom)
	nom = strings.ReplaceAll(nom, "\\", "/")
	nom = path.Base(nom)
	var propre strings.Builder
	for _, caractere := range nom {
		switch {
		case caractere >= 'a' && caractere <= 'z',
			caractere >= 'A' && caractere <= 'Z',
			caractere >= '0' && caractere <= '9',
			caractere == '.', caractere == '-', caractere == '_':
			propre.WriteRune(caractere)
		case caractere == ' ':
			propre.WriteRune('-')
		case caractere > 127:
			propre.WriteRune(caractere)
		}
	}
	resultat := strings.Trim(propre.String(), "-.")
	if resultat == "" {
		return "document"
	}
	return resultat
}
