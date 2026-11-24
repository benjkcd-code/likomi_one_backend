package esmsafrica

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
)

func TestSendUsesSandboxAndDoesNotTreatQueuedAsDelivered(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/messages/send" {
			t.Errorf("requête inattendue: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer esms_test_local" {
			t.Errorf("authentification inattendue: %q", got)
		}
		var body requestBody
		if err := decodeRequest(r, &body); err != nil {
			t.Errorf("corps invalide: %v", err)
		}
		if body.To != "+242069611047" || body.Text != "Code Likomi" || body.SenderID != "eSMSAfrica" {
			t.Errorf("corps inattendu: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"test_123","status":"queued","environment":"test","livemode":false}`))
	}))
	defer server.Close()

	provider, err := newProvider(server.URL, "esms_test_local", "test", "eSMSAfrica", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := provider.Send(context.Background(), sms.Request{
		To: "+242069611047", Text: "Code Likomi",
	})
	if err != nil {
		t.Fatalf("Send() erreur inattendue: %v", err)
	}
	if result.Status != "queued" || result.ID != "test_123" || result.Livemode == nil || *result.Livemode {
		t.Fatalf("réponse inattendue: %+v", result)
	}
}

func TestSendReturnsProviderErrorWithoutProviderMessage(t *testing.T) {
	const secretMessage = "ne pas propager ce détail privé"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = fmt.Fprintf(w, `{"error":{"code":"insufficient_balance","message":%q}}`, secretMessage)
	}))
	defer server.Close()
	provider, err := newProvider(server.URL, "esms_test_local", "test", "", server.Client())
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Send(context.Background(), sms.Request{To: "+242069611047", Text: "Code"})
	var providerErr *sms.ProviderError
	if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusPaymentRequired ||
		providerErr.Code != "insufficient_balance" {
		t.Fatalf("erreur fournisseur inattendue: %#v", err)
	}
	if strings.Contains(err.Error(), secretMessage) || strings.Contains(err.Error(), "esms_test_local") {
		t.Fatal("le message d'erreur expose du contenu privé ou le token")
	}
}

func TestSendRejectsLiveResponseOnTestKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"msg_123","status":"submitted","environment":"live","livemode":true}`))
	}))
	defer server.Close()
	provider, err := newProvider(server.URL, "esms_test_local", "test", "", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Send(context.Background(), sms.Request{To: "+242069611047", Text: "Code"}); err == nil {
		t.Fatal("une réponse LIVE ne doit pas être acceptée en mode test")
	}
}

func TestSendHonorsNetworkTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte(`{"id":"test_123","status":"queued"}`))
	}))
	defer server.Close()
	provider, err := newProvider(server.URL, "esms_test_local", "test", "", &http.Client{
		Timeout: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Send(context.Background(), sms.Request{To: "+242069611047", Text: "Code"}); err == nil {
		t.Fatal("la requête devait expirer")
	}
}

func TestNewRejectsKeyFromWrongEnvironment(t *testing.T) {
	_, err := New(Configuration{
		APIURL:      "https://sms.esmsafrica.io",
		Token:       "esms_live_placeholder",
		Environment: "test",
	})
	if err == nil {
		t.Fatal("une clé LIVE ne doit pas être configurée pour le Sandbox")
	}
}
