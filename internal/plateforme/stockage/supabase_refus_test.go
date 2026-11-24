package stockage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnregistrerTraduitUnRefusDeTypeMIME(t *testing.T) {
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"statusCode":"415","error":"invalid_mime_type","message":"mime type application/octet-stream is not supported"}`))
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.Enregistrer(context.Background(), Fichier{
		Cle:          "teachers/u1/doc/fichier.xlsx",
		Nom:          "fichier.xlsx",
		TypeMIME:     "application/octet-stream",
		TailleOctets: int64(len("contenu")),
	}, strings.NewReader("contenu"))
	if !errors.Is(err, ErrTypeMIMERefuse) {
		t.Fatalf("erreur = %v, attendue refus de type MIME", err)
	}
}

func TestEnregistrerTraduitUnRefusDeStatut415(t *testing.T) {
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnsupportedMediaType)
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.Enregistrer(context.Background(), Fichier{
		Cle:      "teachers/u1/doc/fichier.bin",
		TypeMIME: "application/octet-stream",
	}, strings.NewReader("contenu"))
	if !errors.Is(err, ErrTypeMIMERefuse) {
		t.Fatalf("erreur = %v, attendue refus de type MIME", err)
	}
}

func TestEnregistrerTraduitUnFichierTropVolumineux(t *testing.T) {
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.Enregistrer(context.Background(), Fichier{
		Cle:      "teachers/u1/doc/gros.pdf",
		TypeMIME: "application/pdf",
	}, strings.NewReader("contenu"))
	if !errors.Is(err, ErrFichierTropVolumineux) {
		t.Fatalf("erreur = %v, attendue fichier trop volumineux", err)
	}
}

func TestEnregistrerGardeUneErreurGeneriquePourUnAutreRefus(t *testing.T) {
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"StorageFailure-500","error":"Internal Server Error","message":"Invalid key: secret-object-key"}`))
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.Enregistrer(context.Background(), Fichier{
		Cle:      "teachers/u1/doc/fichier.pdf",
		TypeMIME: "application/pdf",
	}, strings.NewReader("contenu"))
	if err == nil || errors.Is(err, ErrTypeMIMERefuse) || errors.Is(err, ErrFichierTropVolumineux) {
		t.Fatalf("une erreur générique était attendue, obtenue: %v", err)
	}
	var status interface{ StorageHTTPStatus() int }
	if !errors.As(err, &status) || status.StorageHTTPStatus() != http.StatusInternalServerError {
		t.Fatalf("statut HTTP Supabase absent ou incorrect: %v", err)
	}
	var code interface{ StorageErrorCode() string }
	if !errors.As(err, &code) || code.StorageErrorCode() != "StorageFailure-500" {
		t.Fatalf("code d'erreur Supabase absent ou incorrect: %v", err)
	}
	var class interface{ StorageErrorClass() string }
	if !errors.As(err, &class) || class.StorageErrorClass() != "object_key" {
		t.Fatalf("classe d'erreur Supabase absente ou incorrecte: %v", err)
	}
	if strings.Contains(err.Error(), "secret-object-key") {
		t.Fatalf("le message brut de Supabase ne doit pas être conservé: %v", err)
	}
}

func TestAssurerBucketMetAJourUnBucketExistant(t *testing.T) {
	var misAJour bool
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/sac":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                 "sac",
				"file_size_limit":    float64(1024),
				"allowed_mime_types": []string{"application/pdf"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/storage/v1/bucket/sac":
			var corps map[string]any
			body, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(body, &corps); err != nil {
				t.Errorf("corps illisible: %v", err)
			}
			if corps["public"] != false {
				t.Errorf("le bucket doit rester privé: %v", corps["public"])
			}
			types, ok := corps["allowed_mime_types"].([]any)
			if !ok || len(types) != 2 {
				t.Errorf("types MIME transmis = %v", corps["allowed_mime_types"])
			}
			misAJour = true
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("requête inattendue: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.AssurerBucket(
		context.Background(),
		2048,
		[]string{"application/pdf", "image/png"},
	)
	if err != nil {
		t.Fatalf("AssurerBucket() erreur inattendue: %v", err)
	}
	if !misAJour {
		t.Fatal("le bucket existant devait être mis à jour")
	}
}

func TestAssurerBucketRetireLaRestrictionMIMEExistante(t *testing.T) {
	var misAJour bool
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/sac":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                 "sac",
				"file_size_limit":    float64(20 << 20),
				"allowed_mime_types": []string{"application/pdf"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/storage/v1/bucket/sac":
			var body struct {
				Public           bool     `json:"public"`
				FileSizeLimit    string   `json:"file_size_limit"`
				AllowedMIMETypes []string `json:"allowed_mime_types"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("corps illisible: %v", err)
			}
			if body.Public || body.FileSizeLimit != "20971520" ||
				body.AllowedMIMETypes != nil {
				t.Errorf("configuration du bucket inattendue: %+v", body)
			}
			misAJour = true
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("requête inattendue: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	if err := adaptateur.AssurerBucket(context.Background(), 20<<20, nil); err != nil {
		t.Fatalf("AssurerBucket() erreur inattendue: %v", err)
	}
	if !misAJour {
		t.Fatal("le bucket devait être mis à jour sans filtre MIME")
	}
}

func TestAssurerBucketNeTouchePasUneConfigurationIdentique(t *testing.T) {
	var ecritures int
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":                 "sac",
				"file_size_limit":    float64(2048),
				"allowed_mime_types": []string{"image/png", "application/pdf"},
			})
			return
		}
		ecritures++
		w.WriteHeader(http.StatusOK)
	}))
	defer serveur.Close()

	adaptateur, err := NewSupabase(serveur.URL, "sac", "cle-secrete")
	if err != nil {
		t.Fatal(err)
	}
	err = adaptateur.AssurerBucket(
		context.Background(),
		2048,
		[]string{"application/pdf", "image/png"},
	)
	if err != nil {
		t.Fatalf("AssurerBucket() erreur inattendue: %v", err)
	}
	if ecritures != 0 {
		t.Fatalf("aucune écriture attendue, %d reçue(s)", ecritures)
	}
}
