package realtime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSupabaseBroadcasterPublieUneAcceptation(t *testing.T) {
	var receivedPath string
	var receivedKey string
	var receivedAuthorization string
	var receivedPayload map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.EscapedPath()
		receivedKey = r.Header.Get("apikey")
		receivedAuthorization = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&receivedPayload); err != nil {
			t.Errorf("décoder le message: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	broadcaster, err := NewSupabaseBroadcaster(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := broadcaster.PublishClassJoinAccepted(
		context.Background(),
		"student-1",
	); err != nil {
		t.Fatal(err)
	}

	if receivedPath != "/realtime/v1/api/broadcast/student:student-1/events/class_join_accepted" {
		t.Fatalf("chemin inattendu: %q", receivedPath)
	}
	if receivedKey != "test-key" || receivedAuthorization != "Bearer test-key" {
		t.Fatalf("en-têtes d’authentification inattendus: %q / %q", receivedKey, receivedAuthorization)
	}
	if receivedPayload["status"] != "active" {
		t.Fatalf("message inattendu: %+v", receivedPayload)
	}
}

func TestSupabaseBroadcasterRefuseUneReponseErreur(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
	}))
	defer server.Close()

	broadcaster, err := NewSupabaseBroadcaster(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := broadcaster.PublishClassJoinAccepted(
		context.Background(),
		"student-1",
	); err == nil {
		t.Fatal("une réponse 401 doit être signalée")
	}
}

func TestSupabaseBroadcasterPublieUneDemande(t *testing.T) {
	var receivedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	broadcaster, err := NewSupabaseBroadcaster(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := broadcaster.PublishClassJoinRequested(
		context.Background(),
		"11111111-2222-4333-8444-555555555555",
	); err != nil {
		t.Fatal(err)
	}
	if receivedPath != "/realtime/v1/api/broadcast/class:11111111-2222-4333-8444-555555555555:join_requests/events/class_join_requested" {
		t.Fatalf("chemin inattendu: %q", receivedPath)
	}
}

func TestSupabaseBroadcasterPublieUneAnnonceDeClasse(t *testing.T) {
	var receivedPath string
	var receivedPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.EscapedPath()
		if err := json.NewDecoder(r.Body).Decode(&receivedPayload); err != nil {
			t.Errorf("décoder le message: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	broadcaster, err := NewSupabaseBroadcaster(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := broadcaster.PublishClassAnnouncement(
		context.Background(),
		"11111111-2222-4333-8444-555555555555",
	); err != nil {
		t.Fatal(err)
	}

	if receivedPath != "/realtime/v1/api/broadcast/class:11111111-2222-4333-8444-555555555555:announcements/events/class_announcement_published" {
		t.Fatalf("chemin inattendu: %q", receivedPath)
	}
	if len(receivedPayload) != 0 {
		t.Fatalf("l’événement ne doit contenir aucune donnée de l’annonce: %+v", receivedPayload)
	}
}
