package mistral

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/modules/identite/application"
)

const cleTest = "cle-secrete-de-test"

func TestNewOcrExigeUneCle(t *testing.T) {
	if _, err := NewOcr("", "mistral-ocr-latest", "https://api.mistral.ai", time.Second, true); !errors.Is(err, application.ErrExtractionNonConfiguree) {
		t.Fatalf("erreur attendue extraction non configurée, obtenue: %v", err)
	}
}

func TestExtraireEnvoieLesParametresDocumentes(t *testing.T) {
	var recu map[string]any
	var chemin, methode, autorisation string
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chemin = r.URL.Path
		methode = r.Method
		autorisation = r.Header.Get("Authorization")
		corps, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(corps, &recu)
		_, _ = w.Write([]byte(`{"model":"mistral-ocr-latest","pages":[{"index":0,"markdown":"bonjour","tables":[],"images":[],"blocks":[]}]}`))
	}))
	defer serveur.Close()

	ocr, err := NewOcr(cleTest, "", serveur.URL, 5*time.Second, true)
	if err != nil {
		t.Fatalf("NewOcr() erreur inattendue: %v", err)
	}
	resultat, err := ocr.Extraire(context.Background(), application.DocumentAExtraire{
		TypeMIME: "application/pdf",
		Contenu:  []byte("%PDF-1.7 contenu"),
	})
	if err != nil {
		t.Fatalf("Extraire() erreur inattendue: %v", err)
	}

	if methode != http.MethodPost || chemin != "/v1/ocr" {
		t.Fatalf("requête inattendue: %s %s", methode, chemin)
	}
	if autorisation != "Bearer "+cleTest {
		t.Fatalf("en-tête d'authentification inattendu: %q", autorisation)
	}
	if recu["model"] != "mistral-ocr-latest" {
		t.Fatalf("modèle inattendu: %v", recu["model"])
	}
	if recu["table_format"] != "markdown" || recu["include_blocks"] != true {
		t.Fatalf("paramètres OCR inattendus: %+v", recu)
	}
	if recu["include_image_base64"] != true || recu["image_limit"] != float64(limiteImages) {
		t.Fatalf("paramètres d'images inattendus: %+v", recu)
	}
	document, ok := recu["document"].(map[string]any)
	if !ok || document["type"] != "document_url" {
		t.Fatalf("document inattendu: %+v", recu["document"])
	}
	uri, _ := document["document_url"].(string)
	attendu := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 contenu"))
	if uri != attendu {
		t.Fatalf("URI de document inattendue: %q", uri)
	}
	if len(resultat.Pages) != 1 || resultat.Pages[0].Markdown != "bonjour" {
		t.Fatalf("pages inattendues: %+v", resultat.Pages)
	}
}

func TestExtraireImageUtiliseImageURL(t *testing.T) {
	var recu map[string]any
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corps, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(corps, &recu)
		_, _ = w.Write([]byte(`{"pages":[{"index":0,"markdown":"texte"}]}`))
	}))
	defer serveur.Close()

	ocr, err := NewOcr(cleTest, "", serveur.URL, 5*time.Second, false)
	if err != nil {
		t.Fatalf("NewOcr() erreur inattendue: %v", err)
	}
	if _, err := ocr.Extraire(context.Background(), application.DocumentAExtraire{
		TypeMIME: "image/png",
		Contenu:  []byte("png"),
	}); err != nil {
		t.Fatalf("Extraire() erreur inattendue: %v", err)
	}

	document := recu["document"].(map[string]any)
	if document["type"] != "image_url" {
		t.Fatalf("type d'image inattendu: %+v", document)
	}
	if uri, _ := document["image_url"].(string); !strings.HasPrefix(uri, "data:image/png;base64,") {
		t.Fatalf("URI d'image inattendue: %q", uri)
	}
}

func TestExtraireDecodeLesImagesEtLesTableaux(t *testing.T) {
	image := []byte("contenu-image")
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"model": "mistral-ocr-latest",
			"pages": [{
				"index": 0,
				"markdown": "![img-0.jpeg](img-0.jpeg)",
				"tables": [{"id":"tbl-0.html","format":"html","content":"<table></table>"}],
				"images": [{"id":"img-0.jpeg","top_left_x":1,"top_left_y":2,"bottom_right_x":3,"bottom_right_y":4,"image_base64":"data:image/jpeg;base64,` + base64.StdEncoding.EncodeToString(image) + `"}],
				"blocks": [{"type":"title","content":"Titre","top_left_x":0,"top_left_y":0,"bottom_right_x":1,"bottom_right_y":1}]
			}]
		}`))
	}))
	defer serveur.Close()

	ocr, err := NewOcr(cleTest, "", serveur.URL, 5*time.Second, true)
	if err != nil {
		t.Fatalf("NewOcr() erreur inattendue: %v", err)
	}
	resultat, err := ocr.Extraire(context.Background(), application.DocumentAExtraire{
		TypeMIME: "application/pdf",
		Contenu:  []byte("%PDF-"),
	})
	if err != nil {
		t.Fatalf("Extraire() erreur inattendue: %v", err)
	}

	page := resultat.Pages[0]
	if len(page.Images) != 1 || string(page.Images[0].Contenu) != "contenu-image" {
		t.Fatalf("images inattendues: %+v", page.Images)
	}
	if len(page.Tables) != 1 || page.Tables[0].Format != "html" {
		t.Fatalf("tableaux inattendus: %+v", page.Tables)
	}
	if len(page.Blocks) != 1 || page.Blocks[0].Type != "title" {
		t.Fatalf("blocs inattendus: %+v", page.Blocks)
	}
}

func TestExtraireTraduitLesErreursHTTP(t *testing.T) {
	tests := []struct {
		statut  int
		attendu error
	}{
		{statut: http.StatusUnauthorized, attendu: application.ErrExtractionAuthentification},
		{statut: http.StatusForbidden, attendu: application.ErrExtractionAuthentification},
		{statut: http.StatusTooManyRequests, attendu: application.ErrExtractionLimiteDebit},
		{statut: http.StatusRequestEntityTooLarge, attendu: application.ErrExtractionDocumentRefuse},
		{statut: http.StatusUnprocessableEntity, attendu: application.ErrExtractionDocumentRefuse},
		{statut: http.StatusBadRequest, attendu: application.ErrExtractionDocumentRefuse},
		{statut: http.StatusGatewayTimeout, attendu: application.ErrExtractionDelaiDepasse},
		{statut: http.StatusInternalServerError, attendu: application.ErrExtractionIndisponible},
	}

	for _, test := range tests {
		t.Run(http.StatusText(test.statut), func(t *testing.T) {
			serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.statut)
				_, _ = w.Write([]byte(`{"message":"détail interne à ne pas relayer"}`))
			}))
			defer serveur.Close()

			ocr, err := NewOcr(cleTest, "", serveur.URL, 5*time.Second, false)
			if err != nil {
				t.Fatalf("NewOcr() erreur inattendue: %v", err)
			}
			_, err = ocr.Extraire(context.Background(), application.DocumentAExtraire{
				TypeMIME: "application/pdf",
				Contenu:  []byte("%PDF-"),
			})
			if !errors.Is(err, test.attendu) {
				t.Fatalf("erreur = %v, attendue %v", err, test.attendu)
			}
			if err != nil && strings.Contains(err.Error(), cleTest) {
				t.Fatal("l'erreur ne doit jamais contenir la clé API")
			}
		})
	}
}

func TestExtraireRefuseUneReponseInvalide(t *testing.T) {
	tests := map[string]string{
		"json invalide":  `{`,
		"sans page":      `{"model":"mistral-ocr-latest","pages":[]}`,
		"champ manquant": `{"model":"mistral-ocr-latest"}`,
	}
	for nom, corps := range tests {
		t.Run(nom, func(t *testing.T) {
			serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(corps))
			}))
			defer serveur.Close()

			ocr, err := NewOcr(cleTest, "", serveur.URL, 5*time.Second, false)
			if err != nil {
				t.Fatalf("NewOcr() erreur inattendue: %v", err)
			}
			_, err = ocr.Extraire(context.Background(), application.DocumentAExtraire{
				TypeMIME: "application/pdf",
				Contenu:  []byte("%PDF-"),
			})
			if !errors.Is(err, application.ErrExtractionReponseInvalide) {
				t.Fatalf("erreur = %v, attendue réponse invalide", err)
			}
		})
	}
}

func TestExtraireRespecteLeDelai(t *testing.T) {
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"pages":[{"index":0,"markdown":"tard"}]}`))
	}))
	defer serveur.Close()

	ocr, err := NewOcr(cleTest, "", serveur.URL, 50*time.Millisecond, false)
	if err != nil {
		t.Fatalf("NewOcr() erreur inattendue: %v", err)
	}
	_, err = ocr.Extraire(context.Background(), application.DocumentAExtraire{
		TypeMIME: "application/pdf",
		Contenu:  []byte("%PDF-"),
	})
	if !errors.Is(err, application.ErrExtractionDelaiDepasse) {
		t.Fatalf("erreur = %v, attendue dépassement de délai", err)
	}
}
