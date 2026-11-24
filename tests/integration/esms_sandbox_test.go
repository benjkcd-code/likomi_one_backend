package integration

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
	esmsafrica "github.com/amarie/likomi-one-backend/internal/plateforme/sms/esmsafrica"
)

func TestESMSAfricaSandbox(t *testing.T) {
	if os.Getenv("ESMS_RUN_SANDBOX_TEST") != "true" {
		t.Skip("définir ESMS_RUN_SANDBOX_TEST=true pour appeler explicitement le Sandbox eSMS")
	}
	if os.Getenv("ESMS_ENVIRONMENT") != "test" {
		t.Skip("le test Sandbox refuse tout environnement autre que test")
	}
	token := strings.TrimSpace(os.Getenv("ESMS_TOKEN"))
	if !strings.HasPrefix(token, "esms_test_") {
		t.Skip("une clé esms_test_ est nécessaire pour le test d'intégration Sandbox")
	}
	recipient := strings.TrimSpace(os.Getenv("ESMS_SANDBOX_PHONE"))
	if recipient == "" {
		t.Fatal("ESMS_SANDBOX_PHONE doit contenir un numéro E.164 de test")
	}
	apiURL := strings.TrimSpace(os.Getenv("ESMS_API_URL"))
	if apiURL == "" {
		apiURL = "https://sms.esmsafrica.io"
	}
	senderID := strings.TrimSpace(os.Getenv("ESMS_SENDER_ID"))
	if senderID == "" {
		senderID = "eSMSAfrica"
	}

	provider, err := esmsafrica.New(esmsafrica.Configuration{
		APIURL:      apiURL,
		Token:       token,
		Environment: "test",
		SenderID:    senderID,
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("configurer le fournisseur Sandbox: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	response, err := provider.Send(ctx, sms.Request{
		To:   recipient,
		Text: "Likomi One - verification d'integration Sandbox",
	})
	if err != nil {
		t.Fatalf("appel Sandbox eSMS: %v", err)
	}
	if response.ID == "" || response.Status != "queued" || response.Livemode == nil || *response.Livemode {
		t.Fatalf("eSMS n'a pas confirmé un message test: status=%q livemode=%v",
			response.Status, response.Livemode)
	}
}
