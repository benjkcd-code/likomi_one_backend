// Package mistral implémente le port d'extraction documentaire avec l'API OCR
// officielle de Mistral. La clé reste côté serveur et n'apparaît jamais dans une
// réponse, un journal ou un message d'erreur.
package mistral

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const (
	// modeleDefaut est l'alias officiel documenté par Mistral.
	modeleDefaut     = "mistral-ocr-latest"
	cheminOcr        = "/v1/ocr"
	formatTableaux   = "markdown"
	limiteImages     = 20
	tailleMaxReponse = 32 << 20
	delaiMaximal     = 5 * time.Minute
)

// Ocr est l'adaptateur HTTP de POST /v1/ocr.
type Ocr struct {
	baseURL string
	cle     string
	modele  string
	delai   time.Duration
	images  bool
	client  *http.Client
}

// NewOcr prépare l'adaptateur. Une clé absente désactive l'extraction.
func NewOcr(cle, modele, baseURL string, delai time.Duration, images bool) (*Ocr, error) {
	cle = strings.TrimSpace(cle)
	if cle == "" {
		return nil, application.ErrExtractionNonConfiguree
	}
	modele = strings.TrimSpace(modele)
	if modele == "" {
		modele = modeleDefaut
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, errors.New("l'URL de base Mistral est invalide")
	}
	if delai <= 0 || delai > delaiMaximal {
		delai = 45 * time.Second
	}
	return &Ocr{
		baseURL: baseURL,
		cle:     cle,
		modele:  modele,
		delai:   delai,
		images:  images,
		client:  &http.Client{Timeout: delai},
	}, nil
}

type demandeOcr struct {
	Modele             string          `json:"model"`
	Document           demandeDocument `json:"document"`
	FormatTableaux     string          `json:"table_format"`
	InclureBlocs       bool            `json:"include_blocks"`
	InclureImageBase64 bool            `json:"include_image_base64"`
	LimiteImages       int             `json:"image_limit"`
}

type demandeDocument struct {
	Type        string `json:"type"`
	DocumentURL string `json:"document_url,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

type reponseOcr struct {
	Modele string        `json:"model"`
	Pages  []reponsePage `json:"pages"`
}

type reponsePage struct {
	Index    int              `json:"index"`
	Markdown string           `json:"markdown"`
	Header   string           `json:"header"`
	Footer   string           `json:"footer"`
	Tables   []reponseTableau `json:"tables"`
	Images   []reponseImage   `json:"images"`
	Blocs    []reponseBloc    `json:"blocks"`
}

type reponseTableau struct {
	ID      string `json:"id"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

type reponseImage struct {
	ID           string  `json:"id"`
	TopLeftX     float64 `json:"top_left_x"`
	TopLeftY     float64 `json:"top_left_y"`
	BottomRightX float64 `json:"bottom_right_x"`
	BottomRightY float64 `json:"bottom_right_y"`
	ImageBase64  string  `json:"image_base64"`
}

type reponseBloc struct {
	Type         string  `json:"type"`
	Content      string  `json:"content"`
	TopLeftX     float64 `json:"top_left_x"`
	TopLeftY     float64 `json:"top_left_y"`
	BottomRightX float64 `json:"bottom_right_x"`
	BottomRightY float64 `json:"bottom_right_y"`
}

// Extraire envoie le document encodé en base64 et normalise les pages.
func (o *Ocr) Extraire(
	ctx context.Context,
	document application.DocumentAExtraire,
) (application.ResultatExtraction, error) {
	if o == nil {
		return application.ResultatExtraction{}, application.ErrExtractionNonConfiguree
	}
	if len(document.Contenu) == 0 {
		return application.ResultatExtraction{}, application.ErrExtractionDocumentRefuse
	}

	demande := demandeOcr{
		Modele:             o.modele,
		FormatTableaux:     formatTableaux,
		InclureBlocs:       true,
		InclureImageBase64: o.images,
		LimiteImages:       limiteImages,
	}
	donnees := base64.StdEncoding.EncodeToString(document.Contenu)
	uri := "data:" + document.TypeMIME + ";base64," + donnees
	if document.TypeMIME == "application/pdf" {
		demande.Document = demandeDocument{Type: "document_url", DocumentURL: uri}
	} else {
		demande.Document = demandeDocument{Type: "image_url", ImageURL: uri}
	}

	corps, err := json.Marshal(demande)
	if err != nil {
		return application.ResultatExtraction{}, fmt.Errorf("préparer la demande OCR: %w", err)
	}

	ctx, annuler := context.WithTimeout(ctx, o.delai)
	defer annuler()

	requete, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		o.baseURL+cheminOcr,
		bytes.NewReader(corps),
	)
	if err != nil {
		return application.ResultatExtraction{}, fmt.Errorf("préparer la requête OCR: %w", err)
	}
	requete.Header.Set("Authorization", "Bearer "+o.cle)
	requete.Header.Set("Content-Type", "application/json")
	requete.Header.Set("Accept", "application/json")

	reponse, err := o.client.Do(requete)
	if err != nil {
		return application.ResultatExtraction{}, erreurTransport(ctx, err)
	}
	defer reponse.Body.Close()

	if reponse.StatusCode != http.StatusOK {
		return application.ResultatExtraction{}, erreurStatut(reponse.StatusCode)
	}

	contenu, err := io.ReadAll(io.LimitReader(reponse.Body, tailleMaxReponse+1))
	if err != nil {
		return application.ResultatExtraction{}, application.ErrExtractionIndisponible
	}
	if len(contenu) > tailleMaxReponse {
		return application.ResultatExtraction{}, application.ErrExtractionReponseInvalide
	}

	var decodee reponseOcr
	if err := json.Unmarshal(contenu, &decodee); err != nil {
		return application.ResultatExtraction{}, application.ErrExtractionReponseInvalide
	}
	if len(decodee.Pages) == 0 {
		return application.ResultatExtraction{}, application.ErrExtractionReponseInvalide
	}

	resultat := application.ResultatExtraction{
		Modele: decodee.Modele,
		Pages:  make([]application.PageExtraite, 0, len(decodee.Pages)),
	}
	for _, page := range decodee.Pages {
		resultat.Pages = append(resultat.Pages, application.PageExtraite{
			Index:    page.Index,
			Markdown: page.Markdown,
			Header:   page.Header,
			Footer:   page.Footer,
			Tables:   tableaux(page.Tables),
			Images:   images(page.Images),
			Blocks:   blocs(page.Blocs),
		})
	}
	sort.SliceStable(resultat.Pages, func(i, j int) bool {
		return resultat.Pages[i].Index < resultat.Pages[j].Index
	})
	return resultat, nil
}

func tableaux(source []reponseTableau) []application.CourseSourceTable {
	if len(source) == 0 {
		return nil
	}
	resultat := make([]application.CourseSourceTable, 0, len(source))
	for _, tableau := range source {
		if strings.TrimSpace(tableau.Content) == "" {
			continue
		}
		format := strings.ToLower(strings.TrimSpace(tableau.Format))
		if format == "" {
			format = "markdown"
		}
		resultat = append(resultat, application.CourseSourceTable{
			Format:  format,
			Content: tableau.Content,
		})
	}
	return resultat
}

func images(source []reponseImage) []application.ImageExtraite {
	if len(source) == 0 {
		return nil
	}
	resultat := make([]application.ImageExtraite, 0, len(source))
	for _, image := range source {
		resultat = append(resultat, application.ImageExtraite{
			ID:           image.ID,
			TopLeftX:     image.TopLeftX,
			TopLeftY:     image.TopLeftY,
			BottomRightX: image.BottomRightX,
			BottomRightY: image.BottomRightY,
			Contenu:      decoderImage(image.ImageBase64),
		})
	}
	return resultat
}

func blocs(source []reponseBloc) []application.CourseSourceBlock {
	if len(source) == 0 {
		return nil
	}
	resultat := make([]application.CourseSourceBlock, 0, len(source))
	for _, bloc := range source {
		resultat = append(resultat, application.CourseSourceBlock{
			Type:         bloc.Type,
			Content:      bloc.Content,
			TopLeftX:     bloc.TopLeftX,
			TopLeftY:     bloc.TopLeftY,
			BottomRightX: bloc.BottomRightX,
			BottomRightY: bloc.BottomRightY,
		})
	}
	return resultat
}

// decoderImage accepte une chaîne base64 nue ou une URI de données.
func decoderImage(valeur string) []byte {
	valeur = strings.TrimSpace(valeur)
	if valeur == "" {
		return nil
	}
	if index := strings.Index(valeur, ";base64,"); index >= 0 {
		valeur = valeur[index+len(";base64,"):]
	}
	donnees, err := base64.StdEncoding.DecodeString(valeur)
	if err != nil {
		return nil
	}
	return donnees
}

func erreurStatut(statut int) error {
	switch {
	case statut == http.StatusUnauthorized || statut == http.StatusForbidden:
		return application.ErrExtractionAuthentification
	case statut == http.StatusTooManyRequests:
		return application.ErrExtractionLimiteDebit
	case statut == http.StatusRequestEntityTooLarge,
		statut == http.StatusUnsupportedMediaType,
		statut == http.StatusUnprocessableEntity,
		statut == http.StatusBadRequest:
		return application.ErrExtractionDocumentRefuse
	case statut == http.StatusRequestTimeout || statut == http.StatusGatewayTimeout:
		return application.ErrExtractionDelaiDepasse
	default:
		return application.ErrExtractionIndisponible
	}
}

func erreurTransport(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return application.ErrExtractionDelaiDepasse
	}
	var erreurNet net.Error
	if errors.As(err, &erreurNet) && erreurNet.Timeout() {
		return application.ErrExtractionDelaiDepasse
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return application.ErrExtractionDelaiDepasse
	}
	return application.ErrExtractionIndisponible
}

var _ application.ExtracteurDocuments = (*Ocr)(nil)
