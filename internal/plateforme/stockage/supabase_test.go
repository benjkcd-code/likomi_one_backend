package stockage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSupabaseEnregistrePuisSigneUnFichier(t *testing.T) {
	var recu int
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cle-secrete" {
			t.Errorf("en-tête Authorization = %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/storage/v1/object/sac/teachers/u1/doc/fichier.pdf":
			body, _ := io.ReadAll(r.Body)
			if string(body) != "contenu" {
				t.Errorf("contenu reçu = %q", body)
			}
			if r.Header.Get("Content-Type") != "application/pdf" {
				t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
			}
			recu++
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/storage/v1/object/sign/sac/teachers/u1/doc/fichier.pdf":
			var corps map[string]int64
			if err := json.NewDecoder(r.Body).Decode(&corps); err != nil {
				t.Errorf("corps signé illisible: %v", err)
			}
			if corps["expiresIn"] != 600 {
				t.Errorf("expiresIn = %d", corps["expiresIn"])
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"signedURL": "/object/sign/sac/teachers/u1/doc/fichier.pdf?token=abc",
			})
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
	err = adaptateur.Enregistrer(context.Background(), Fichier{
		Cle:          "teachers/u1/doc/fichier.pdf",
		Nom:          "fichier.pdf",
		TypeMIME:     "application/pdf",
		TailleOctets: int64(len("contenu")),
	}, strings.NewReader("contenu"))
	if err != nil {
		t.Fatalf("Enregistrer() erreur inattendue: %v", err)
	}

	lien, err := adaptateur.URLTemporaire(
		context.Background(),
		"teachers/u1/doc/fichier.pdf",
		10*time.Minute,
	)
	if err != nil {
		t.Fatalf("URLTemporaire() erreur inattendue: %v", err)
	}
	attendu := serveur.URL + "/storage/v1/object/sign/sac/teachers/u1/doc/fichier.pdf?token=abc"
	if lien != attendu {
		t.Fatalf("lien = %q, attendu %q", lien, attendu)
	}
	if recu != 1 {
		t.Fatalf("envois = %d", recu)
	}
}

func TestSupabaseSupprimeEtCreeLeBucket(t *testing.T) {
	var supprime bool
	var cree bool
	serveur := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/storage/v1/object/sac":
			var corps struct {
				Prefixes []string `json:"prefixes"`
			}
			if err := json.NewDecoder(r.Body).Decode(&corps); err != nil {
				t.Errorf("corps illisible: %v", err)
			}
			if len(corps.Prefixes) != 1 || corps.Prefixes[0] != "teachers/u1/doc/fichier.pdf" {
				t.Errorf("préfixes = %v", corps.Prefixes)
			}
			supprime = true
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/storage/v1/bucket/sac":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/storage/v1/bucket":
			var corps map[string]any
			if err := json.NewDecoder(r.Body).Decode(&corps); err != nil {
				t.Errorf("corps illisible: %v", err)
			}
			if corps["id"] != "sac" || corps["public"] != false {
				t.Errorf("bucket demandé = %v", corps)
			}
			cree = true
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
	if err := adaptateur.Supprimer(context.Background(), "teachers/u1/doc/fichier.pdf"); err != nil {
		t.Fatalf("Supprimer() erreur inattendue: %v", err)
	}
	if err := adaptateur.AssurerBucket(context.Background(), 1024, []string{"application/pdf"}); err != nil {
		t.Fatalf("AssurerBucket() erreur inattendue: %v", err)
	}
	if !supprime || !cree {
		t.Fatalf("suppression=%v création=%v", supprime, cree)
	}
}
