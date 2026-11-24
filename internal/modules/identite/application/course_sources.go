package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/amarie/likomi-one-backend/internal/commun/identifiants"
	domaine "github.com/amarie/likomi-one-backend/internal/modules/identite/domain"
	"github.com/amarie/likomi-one-backend/internal/plateforme/stockage"
)

// Erreurs métier des sources de cours.
var (
	ErrSourceCoursIntrouvable      = errors.New("la source du cours est introuvable")
	ErrSourceCoursInvalide         = errors.New("les informations de la source sont invalides")
	ErrSourceCoursFichierRefuse    = errors.New("le fichier de la source est refusé")
	ErrSourceCoursFormatRefuse     = errors.New("le format du fichier n'est pas accepté")
	ErrSourceCoursTropVolumineux   = errors.New("le fichier dépasse la taille autorisée")
	ErrSourceCoursStockageIndispo  = errors.New("le stockage des fichiers n'est pas configuré")
	ErrSourceCoursCoursIntrouvable = errors.New("le cours est introuvable")
	ErrSourceCoursDocumentTropLong = errors.New("le document contient trop de pages")
)

// Erreurs d'extraction, renvoyées par l'adaptateur OCR et traduites en HTTP.
var (
	ErrExtractionNonConfiguree    = errors.New("l'extraction OCR n'est pas configurée")
	ErrExtractionAuthentification = errors.New("le fournisseur OCR a refusé l'authentification")
	ErrExtractionLimiteDebit      = errors.New("le fournisseur OCR limite le débit")
	ErrExtractionDocumentRefuse   = errors.New("le fournisseur OCR a refusé le document")
	ErrExtractionIndisponible     = errors.New("le fournisseur OCR est indisponible")
	ErrExtractionDelaiDepasse     = errors.New("le fournisseur OCR n'a pas répondu à temps")
	ErrExtractionReponseInvalide  = errors.New("la réponse du fournisseur OCR est invalide")
)

const (
	maxSourceNomFichier = 180
	maxSourceTexte      = 1000000
	maxSourcePages      = 500
	maxSourceParCours   = 20
)

// CourseSourceTable restitue un tableau reconnu, en Markdown ou en HTML.
type CourseSourceTable struct {
	Format  string `json:"format"`
	Content string `json:"content"`
}

// CourseSourceImage référence une image reconnue dans une page. StorageKey est
// renseignée lorsque l'image extraite a été conservée dans le stockage privé.
type CourseSourceImage struct {
	ID           string  `json:"id"`
	TopLeftX     float64 `json:"top_left_x"`
	TopLeftY     float64 `json:"top_left_y"`
	BottomRightX float64 `json:"bottom_right_x"`
	BottomRightY float64 `json:"bottom_right_y"`
	StorageKey   string  `json:"storage_key,omitempty"`
}

// CourseSourceBlock décrit un bloc structurel reconnu, dans l'ordre de lecture.
type CourseSourceBlock struct {
	Type         string  `json:"type"`
	Content      string  `json:"content"`
	TopLeftX     float64 `json:"top_left_x,omitempty"`
	TopLeftY     float64 `json:"top_left_y,omitempty"`
	BottomRightX float64 `json:"bottom_right_x,omitempty"`
	BottomRightY float64 `json:"bottom_right_y,omitempty"`
}

// CourseSourcePage conserve le contenu extrait d'une page, dans l'ordre du document.
type CourseSourcePage struct {
	Index  int                 `json:"index"`
	Text   string              `json:"text"`
	Header string              `json:"header,omitempty"`
	Footer string              `json:"footer,omitempty"`
	Tables []CourseSourceTable `json:"tables,omitempty"`
	Images []CourseSourceImage `json:"images,omitempty"`
	Blocks []CourseSourceBlock `json:"blocks,omitempty"`
}

// CourseSource décrit un PDF ou une image importé pour servir de source à un cours.
type CourseSource struct {
	ID          string
	CourseID    string
	SourceType  string
	Status      string
	FileName    string
	MimeType    string
	SizeBytes   int64
	PageCount   int
	Text        string
	Pages       []CourseSourcePage
	Model       string
	Validated   bool
	FailureCode string
	CreatedAt   time.Time
}

// CourseSourceInput décrit le document transmis par le professeur.
type CourseSourceInput struct {
	FileName string
	CourseID string
	Contenu  []byte
}

// CourseSourceModification décrit une correction ou une validation de source.
type CourseSourceModification struct {
	Texte    *string
	Pages    []CourseSourcePage
	Valider  bool
	CourseID *string
}

// CourseSourceCreation décrit la source à persister avant l'extraction.
type CourseSourceCreation struct {
	Type     string
	FileName string
	MimeType string
	Size     int64
	Cle      string
	CourseID string
}

// CourseSourceExtraction décrit le résultat OCR à enregistrer.
type CourseSourceExtraction struct {
	PageCount int
	Texte     string
	Pages     []CourseSourcePage
	Modele    string
}

// CourseSourceFile référence le fichier original d'une source.
type CourseSourceFile struct {
	Cle      string
	MimeType string
	Nom      string
}

// DocumentAExtraire est le document transmis au fournisseur d'extraction.
type DocumentAExtraire struct {
	TypeMIME string
	Nom      string
	Contenu  []byte
}

// PageExtraite est une page renvoyée par le fournisseur d'extraction.
type PageExtraite struct {
	Index    int
	Markdown string
	Header   string
	Footer   string
	Tables   []CourseSourceTable
	Images   []ImageExtraite
	Blocks   []CourseSourceBlock
}

// ImageExtraite porte les octets de l'image reconnue, avant conservation.
type ImageExtraite struct {
	ID           string
	TopLeftX     float64
	TopLeftY     float64
	BottomRightX float64
	BottomRightY float64
	Contenu      []byte
}

// ResultatExtraction est le résultat normalisé d'un fournisseur d'extraction.
type ResultatExtraction struct {
	Modele string
	Pages  []PageExtraite
}

// ExtracteurDocuments est le port implémenté par un fournisseur d'extraction.
type ExtracteurDocuments interface {
	Extraire(context.Context, DocumentAExtraire) (ResultatExtraction, error)
}

// CourseSourceRepository persiste les sources et leurs fichiers.
type CourseSourceRepository interface {
	CreateCourseSource(context.Context, domaine.UserID, CourseSourceCreation) (CourseSource, error)
	CourseOwnedByTeacher(context.Context, domaine.UserID, string) (bool, error)
	UpdateCourseSourceExtraction(context.Context, domaine.UserID, string, CourseSourceExtraction) error
	FailCourseSource(context.Context, domaine.UserID, string, string) error
	ListCourseSources(context.Context, domaine.UserID, string) ([]CourseSource, error)
	GetCourseSource(context.Context, domaine.UserID, string) (CourseSource, error)
	UpdateCourseSourceText(context.Context, domaine.UserID, string, string, []CourseSourcePage) error
	ValidateCourseSource(context.Context, domaine.UserID, string) error
	AssociateCourseSource(context.Context, domaine.UserID, string, string) error
	DeleteCourseSource(context.Context, domaine.UserID, string) (string, error)
	GetCourseSourceFile(context.Context, domaine.UserID, string) (CourseSourceFile, error)
}

// CourseSourceService regroupe l'import, la correction et la validation des sources.
type CourseSourceService struct {
	repository      CourseSourceRepository
	stockage        stockage.Stockage
	extracteur      ExtracteurDocuments
	lienDuree       time.Duration
	tailleMaxPDF    int64
	tailleMaxImage  int64
	imagesExtraites bool
}

func NewCourseSourceService(
	repository CourseSourceRepository,
	magasin stockage.Stockage,
	extracteur ExtracteurDocuments,
	lienDuree time.Duration,
	tailleMaxPDF, tailleMaxImage int64,
	imagesExtraites bool,
) (*CourseSourceService, error) {
	if repository == nil {
		return nil, errors.New("le repository des sources de cours est requis")
	}
	if lienDuree <= 0 {
		lienDuree = time.Hour
	}
	if tailleMaxPDF <= 0 {
		tailleMaxPDF = 20 << 20
	}
	if tailleMaxImage <= 0 {
		tailleMaxImage = 10 << 20
	}
	return &CourseSourceService{
		repository:      repository,
		stockage:        magasin,
		extracteur:      extracteur,
		lienDuree:       lienDuree,
		tailleMaxPDF:    tailleMaxPDF,
		tailleMaxImage:  tailleMaxImage,
		imagesExtraites: imagesExtraites,
	}, nil
}

// TailleMaxUpload renvoie la plus grande taille acceptée, pour borner le corps HTTP.
func (s *CourseSourceService) TailleMaxUpload() int64 {
	if s.tailleMaxImage > s.tailleMaxPDF {
		return s.tailleMaxImage
	}
	return s.tailleMaxPDF
}

// Extraire enregistre le fichier, l'envoie au fournisseur OCR et conserve le résultat.
func (s *CourseSourceService) Extraire(
	ctx context.Context,
	principal Principal,
	input CourseSourceInput,
) (CourseSource, error) {
	if err := verifierProfesseur(principal); err != nil {
		return CourseSource{}, err
	}
	if s.extracteur == nil {
		return CourseSource{}, ErrExtractionNonConfiguree
	}
	nom := nomFichierSur(input.FileName)
	courseID := strings.TrimSpace(input.CourseID)
	if nom == "" || utf8.RuneCountInString(nom) > maxSourceNomFichier {
		return CourseSource{}, ErrSourceCoursFichierRefuse
	}
	if courseID != "" && !uuidPattern.MatchString(courseID) {
		return CourseSource{}, ErrSourceCoursInvalide
	}
	if len(input.Contenu) == 0 {
		return CourseSource{}, ErrSourceCoursFichierRefuse
	}

	typeSource, typeMIME, ok := typeReel(input.Contenu)
	if !ok {
		return CourseSource{}, ErrSourceCoursFormatRefuse
	}
	if !extensionCompatible(nom, typeMIME) {
		return CourseSource{}, ErrSourceCoursFormatRefuse
	}
	limite := s.tailleMaxPDF
	if typeSource == "image" {
		limite = s.tailleMaxImage
	}
	if int64(len(input.Contenu)) > limite {
		return CourseSource{}, ErrSourceCoursTropVolumineux
	}
	if s.stockage == nil {
		return CourseSource{}, ErrSourceCoursStockageIndispo
	}
	if courseID != "" {
		proprietaire, err := s.repository.CourseOwnedByTeacher(ctx, principal.UserID(), courseID)
		if err != nil {
			return CourseSource{}, err
		}
		if !proprietaire {
			return CourseSource{}, ErrSourceCoursCoursIntrouvable
		}
	}

	identifiant, err := identifiants.NouveauUUID()
	if err != nil {
		return CourseSource{}, fmt.Errorf("préparer l'identifiant de la source: %w", err)
	}
	cle := path.Join(
		"teachers",
		principal.UserID().String(),
		"sources",
		formaterUUID(identifiant),
		nomStockage(nom),
	)
	if err := s.stockage.Enregistrer(ctx, stockage.Fichier{
		Cle:          cle,
		Nom:          nom,
		TypeMIME:     typeMIME,
		TailleOctets: int64(len(input.Contenu)),
	}, bytes.NewReader(input.Contenu)); err != nil {
		if errors.Is(err, stockage.ErrTypeMIMERefuse) {
			return CourseSource{}, ErrSourceCoursFormatRefuse
		}
		if errors.Is(err, stockage.ErrFichierTropVolumineux) {
			return CourseSource{}, ErrSourceCoursTropVolumineux
		}
		return CourseSource{}, fmt.Errorf("envoyer le fichier de la source: %w", err)
	}

	source, err := s.repository.CreateCourseSource(ctx, principal.UserID(), CourseSourceCreation{
		Type:     typeSource,
		FileName: nom,
		MimeType: typeMIME,
		Size:     int64(len(input.Contenu)),
		Cle:      cle,
		CourseID: courseID,
	})
	if err != nil {
		// Le fichier vient d'être envoyé : ne pas le laisser orphelin.
		_ = s.stockage.Supprimer(ctx, cle)
		return CourseSource{}, err
	}
	return s.extraireEtEnregistrer(ctx, principal, source, input.Contenu)
}

// Relancer refait l'extraction d'une source à partir du fichier déjà stocké.
func (s *CourseSourceService) Relancer(
	ctx context.Context,
	principal Principal,
	sourceID string,
) (CourseSource, error) {
	if err := verifierProfesseur(principal); err != nil {
		return CourseSource{}, err
	}
	sourceID = strings.TrimSpace(sourceID)
	if !uuidPattern.MatchString(sourceID) {
		return CourseSource{}, ErrSourceCoursIntrouvable
	}
	if s.extracteur == nil {
		return CourseSource{}, ErrExtractionNonConfiguree
	}
	if s.stockage == nil {
		return CourseSource{}, ErrSourceCoursStockageIndispo
	}
	fichier, err := s.repository.GetCourseSourceFile(ctx, principal.UserID(), sourceID)
	if err != nil {
		return CourseSource{}, err
	}
	if fichier.Cle == "" {
		return CourseSource{}, ErrSourceCoursIntrouvable
	}

	lecteur, err := s.stockage.Ouvrir(ctx, fichier.Cle)
	if err != nil {
		return CourseSource{}, fmt.Errorf("ouvrir le fichier de la source: %w", err)
	}
	defer lecteur.Close()

	limite := s.tailleMaxImage
	if fichier.MimeType == "application/pdf" {
		limite = s.tailleMaxPDF
	}
	contenu, err := lireAuPlus(lecteur, limite)
	if err != nil {
		return CourseSource{}, err
	}

	source, err := s.repository.GetCourseSource(ctx, principal.UserID(), sourceID)
	if err != nil {
		return CourseSource{}, err
	}
	return s.extraireEtEnregistrer(ctx, principal, source, contenu)
}

func (s *CourseSourceService) extraireEtEnregistrer(
	ctx context.Context,
	principal Principal,
	source CourseSource,
	contenu []byte,
) (CourseSource, error) {
	if s.extracteur == nil {
		return CourseSource{}, ErrExtractionNonConfiguree
	}
	resultat, err := s.extracteur.Extraire(ctx, DocumentAExtraire{
		TypeMIME: source.MimeType,
		Nom:      source.FileName,
		Contenu:  contenu,
	})
	if err != nil {
		_ = s.repository.FailCourseSource(
			ctx,
			principal.UserID(),
			source.ID,
			codeEchecExtraction(err),
		)
		return CourseSource{}, err
	}
	if len(resultat.Pages) == 0 {
		_ = s.repository.FailCourseSource(ctx, principal.UserID(), source.ID, "ocr_response_invalid")
		return CourseSource{}, ErrExtractionReponseInvalide
	}
	if len(resultat.Pages) > maxSourcePages {
		_ = s.repository.FailCourseSource(ctx, principal.UserID(), source.ID, "document_too_long")
		return CourseSource{}, ErrSourceCoursDocumentTropLong
	}

	sort.SliceStable(resultat.Pages, func(i, j int) bool {
		return resultat.Pages[i].Index < resultat.Pages[j].Index
	})
	pages := make([]CourseSourcePage, 0, len(resultat.Pages))
	for _, page := range resultat.Pages {
		convertie := CourseSourcePage{
			Index:  page.Index,
			Text:   page.Markdown,
			Header: page.Header,
			Footer: page.Footer,
			Tables: page.Tables,
			Blocks: page.Blocks,
		}
		for _, image := range page.Images {
			convertie.Images = append(
				convertie.Images,
				s.conserverImage(ctx, principal, source.ID, page.Index, image),
			)
		}
		pages = append(pages, convertie)
	}
	texte := texteDesPages(pages)
	if err := s.repository.UpdateCourseSourceExtraction(
		ctx,
		principal.UserID(),
		source.ID,
		CourseSourceExtraction{
			PageCount: len(pages),
			Texte:     texte,
			Pages:     pages,
			Modele:    resultat.Modele,
		},
	); err != nil {
		return CourseSource{}, err
	}

	source.Status = "ready"
	source.PageCount = len(pages)
	source.Text = texte
	source.Pages = pages
	source.Model = resultat.Modele
	source.FailureCode = ""
	return source, nil
}

func (s *CourseSourceService) conserverImage(
	ctx context.Context,
	principal Principal,
	sourceID string,
	pageIndex int,
	image ImageExtraite,
) CourseSourceImage {
	reference := CourseSourceImage{
		ID:           image.ID,
		TopLeftX:     image.TopLeftX,
		TopLeftY:     image.TopLeftY,
		BottomRightX: image.BottomRightX,
		BottomRightY: image.BottomRightY,
	}
	if !s.imagesExtraites || s.stockage == nil || len(image.Contenu) == 0 {
		return reference
	}
	cle := path.Join(
		"teachers",
		principal.UserID().String(),
		"sources",
		sourceID,
		"pages",
		fmt.Sprintf("page-%d-%s", pageIndex, nomStockage(image.ID)),
	)
	// Une image non conservée n'annule pas l'extraction du texte.
	if err := s.stockage.Enregistrer(ctx, stockage.Fichier{
		Cle:          cle,
		Nom:          image.ID,
		TypeMIME:     typeMIMEImage(image.Contenu),
		TailleOctets: int64(len(image.Contenu)),
	}, bytes.NewReader(image.Contenu)); err == nil {
		reference.StorageKey = cle
	}
	return reference
}

// Lister renvoie les sources du professeur, éventuellement filtrées par cours.
func (s *CourseSourceService) Lister(
	ctx context.Context,
	principal Principal,
	courseID string,
) ([]CourseSource, error) {
	if err := verifierProfesseur(principal); err != nil {
		return nil, err
	}
	courseID = strings.TrimSpace(courseID)
	if courseID != "" && !uuidPattern.MatchString(courseID) {
		return nil, ErrSourceCoursInvalide
	}
	sources, err := s.repository.ListCourseSources(ctx, principal.UserID(), courseID)
	if err != nil {
		return nil, err
	}
	if sources == nil {
		sources = []CourseSource{}
	}
	return sources, nil
}

// Lire renvoie une source du professeur.
func (s *CourseSourceService) Lire(
	ctx context.Context,
	principal Principal,
	sourceID string,
) (CourseSource, error) {
	if err := verifierProfesseur(principal); err != nil {
		return CourseSource{}, err
	}
	sourceID = strings.TrimSpace(sourceID)
	if !uuidPattern.MatchString(sourceID) {
		return CourseSource{}, ErrSourceCoursIntrouvable
	}
	return s.repository.GetCourseSource(ctx, principal.UserID(), sourceID)
}

// Modifier enregistre les corrections du professeur, puis valide ou associe si demandé.
func (s *CourseSourceService) Modifier(
	ctx context.Context,
	principal Principal,
	sourceID string,
	modification CourseSourceModification,
) (CourseSource, error) {
	source, err := s.Lire(ctx, principal, sourceID)
	if err != nil {
		return CourseSource{}, err
	}
	if source.Status != "ready" {
		return CourseSource{}, ErrSourceCoursInvalide
	}

	texte := source.Text
	pages := source.Pages
	if modification.Texte != nil {
		texte = strings.TrimSpace(*modification.Texte)
		if utf8.RuneCountInString(texte) > maxSourceTexte {
			return CourseSource{}, ErrSourceCoursInvalide
		}
	}
	if len(modification.Pages) > 0 {
		corrigees, err := corrigerPages(pages, modification.Pages)
		if err != nil {
			return CourseSource{}, err
		}
		pages = corrigees
		if modification.Texte == nil {
			texte = texteDesPages(pages)
		}
	}
	if modification.Texte != nil || len(modification.Pages) > 0 {
		if err := s.repository.UpdateCourseSourceText(
			ctx,
			principal.UserID(),
			source.ID,
			texte,
			pages,
		); err != nil {
			return CourseSource{}, err
		}
	}

	if modification.Valider {
		if err := s.repository.ValidateCourseSource(ctx, principal.UserID(), source.ID); err != nil {
			return CourseSource{}, err
		}
	}
	if modification.CourseID != nil {
		courseID := strings.TrimSpace(*modification.CourseID)
		if courseID != "" {
			if !uuidPattern.MatchString(courseID) {
				return CourseSource{}, ErrSourceCoursInvalide
			}
			if !source.Validated && !modification.Valider {
				return CourseSource{}, ErrSourceCoursInvalide
			}
			proprietaire, err := s.repository.CourseOwnedByTeacher(ctx, principal.UserID(), courseID)
			if err != nil {
				return CourseSource{}, err
			}
			if !proprietaire {
				return CourseSource{}, ErrSourceCoursCoursIntrouvable
			}
		}
		if err := s.repository.AssociateCourseSource(
			ctx,
			principal.UserID(),
			source.ID,
			courseID,
		); err != nil {
			return CourseSource{}, err
		}
	}
	return s.repository.GetCourseSource(ctx, principal.UserID(), source.ID)
}

// Supprimer retire la source, son fichier original et ses images extraites.
func (s *CourseSourceService) Supprimer(
	ctx context.Context,
	principal Principal,
	sourceID string,
) error {
	if err := verifierProfesseur(principal); err != nil {
		return err
	}
	sourceID = strings.TrimSpace(sourceID)
	if !uuidPattern.MatchString(sourceID) {
		return ErrSourceCoursIntrouvable
	}
	cle, err := s.repository.DeleteCourseSource(ctx, principal.UserID(), sourceID)
	if err != nil {
		return err
	}
	if s.stockage != nil {
		if cle != "" {
			// Une suppression manquée côté stockage ne bloque pas le professeur.
			_ = s.stockage.Supprimer(ctx, cle)
		}
		_ = s.stockage.Supprimer(ctx, path.Join(
			"teachers",
			principal.UserID().String(),
			"sources",
			sourceID,
		))
	}
	return nil
}

// LienFichier renvoie une URL signée de courte durée vers le fichier original.
func (s *CourseSourceService) LienFichier(
	ctx context.Context,
	principal Principal,
	sourceID string,
) (string, time.Time, error) {
	source, err := s.Lire(ctx, principal, sourceID)
	if err != nil {
		return "", time.Time{}, err
	}
	if s.stockage == nil {
		return "", time.Time{}, ErrSourceCoursStockageIndispo
	}
	fichier, err := s.repository.GetCourseSourceFile(ctx, principal.UserID(), source.ID)
	if err != nil {
		return "", time.Time{}, err
	}
	if fichier.Cle == "" {
		return "", time.Time{}, ErrSourceCoursIntrouvable
	}
	lien, err := s.stockage.URLTemporaire(ctx, fichier.Cle, s.lienDuree)
	if err != nil {
		return "", time.Time{}, err
	}
	return lien, time.Now().Add(s.lienDuree), nil
}

// SourceIDsValides normalise et contrôle les sources associées à un cours.
func SourceIDsValides(sourceIDs []string) ([]string, error) {
	if len(sourceIDs) > maxSourceParCours {
		return nil, ErrSourceCoursInvalide
	}
	vus := make(map[string]struct{}, len(sourceIDs))
	resultat := make([]string, 0, len(sourceIDs))
	for _, sourceID := range sourceIDs {
		sourceID = strings.TrimSpace(sourceID)
		if sourceID == "" {
			continue
		}
		if !uuidPattern.MatchString(sourceID) {
			return nil, ErrSourceCoursInvalide
		}
		if _, existe := vus[sourceID]; existe {
			continue
		}
		vus[sourceID] = struct{}{}
		resultat = append(resultat, sourceID)
	}
	return resultat, nil
}

func corrigerPages(
	actuelles []CourseSourcePage,
	corrections []CourseSourcePage,
) ([]CourseSourcePage, error) {
	index := make(map[int]int, len(actuelles))
	for position, page := range actuelles {
		index[page.Index] = position
	}
	resultat := make([]CourseSourcePage, len(actuelles))
	copy(resultat, actuelles)
	for _, correction := range corrections {
		position, existe := index[correction.Index]
		if !existe {
			return nil, ErrSourceCoursInvalide
		}
		texte := strings.TrimSpace(correction.Text)
		if utf8.RuneCountInString(texte) > maxSourceTexte {
			return nil, ErrSourceCoursInvalide
		}
		resultat[position].Text = texte
	}
	return resultat, nil
}

func texteDesPages(pages []CourseSourcePage) string {
	var tampon strings.Builder
	for _, page := range pages {
		texte := strings.TrimSpace(page.Text)
		if texte == "" {
			continue
		}
		if tampon.Len() > 0 {
			tampon.WriteString("\n\n")
		}
		tampon.WriteString(texte)
	}
	return tampon.String()
}

func codeEchecExtraction(err error) string {
	switch {
	case errors.Is(err, ErrExtractionNonConfiguree):
		return "ocr_unavailable"
	case errors.Is(err, ErrExtractionAuthentification):
		return "ocr_authentication_failed"
	case errors.Is(err, ErrExtractionLimiteDebit):
		return "ocr_rate_limited"
	case errors.Is(err, ErrExtractionDocumentRefuse):
		return "ocr_document_rejected"
	case errors.Is(err, ErrExtractionDelaiDepasse):
		return "ocr_timeout"
	case errors.Is(err, ErrExtractionReponseInvalide):
		return "ocr_response_invalid"
	default:
		return "ocr_unavailable"
	}
}

// typeReel identifie le format à partir des octets, jamais du nom ni de l'en-tête.
func typeReel(contenu []byte) (typeSource, typeMIME string, ok bool) {
	switch {
	case entetePDF(contenu):
		return "pdf", "application/pdf", true
	case len(contenu) >= 8 && bytes.Equal(contenu[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image", "image/png", true
	case len(contenu) >= 3 && contenu[0] == 0xff && contenu[1] == 0xd8 && contenu[2] == 0xff:
		return "image", "image/jpeg", true
	case len(contenu) >= 12 && string(contenu[:4]) == "RIFF" && string(contenu[8:12]) == "WEBP":
		return "image", "image/webp", true
	default:
		return "", "", false
	}
}

// entetePDF accepte un en-tête %PDF- situé dans les 1024 premiers octets,
// comme le tolère la spécification PDF.
func entetePDF(contenu []byte) bool {
	limite := len(contenu)
	if limite > 1024 {
		limite = 1024
	}
	return bytes.Contains(contenu[:limite], []byte("%PDF-"))
}

func typeMIMEImage(contenu []byte) string {
	if _, typeMIME, ok := typeReel(contenu); ok {
		return typeMIME
	}
	return "application/octet-stream"
}

func extensionCompatible(nom, typeMIME string) bool {
	extension := strings.ToLower(path.Ext(nomFichierSur(nom)))
	switch typeMIME {
	case "application/pdf":
		return extension == ".pdf"
	case "image/png":
		return extension == ".png"
	case "image/jpeg":
		return extension == ".jpg" || extension == ".jpeg"
	case "image/webp":
		return extension == ".webp"
	default:
		return false
	}
}

func nomFichierSur(nom string) string {
	nom = strings.ReplaceAll(strings.TrimSpace(nom), "\\", "/")
	return path.Base(nom)
}

func lireAuPlus(lecteur io.Reader, limite int64) ([]byte, error) {
	tampon := make([]byte, 0, 64<<10)
	bloc := make([]byte, 32<<10)
	var total int64
	for {
		n, err := lecteur.Read(bloc)
		if n > 0 {
			total += int64(n)
			if total > limite {
				return nil, ErrSourceCoursTropVolumineux
			}
			tampon = append(tampon, bloc[:n]...)
		}
		if errors.Is(err, io.EOF) {
			return tampon, nil
		}
		if err != nil {
			return nil, fmt.Errorf("lire le fichier de la source: %w", err)
		}
	}
}
