package esmsafrica

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/amarie/likomi-one-backend/internal/plateforme/sms"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	maxResponseBytes   = 1 << 20
)

type Configuration struct {
	APIURL      string
	Token       string
	Environment string
	SenderID    string
	Timeout     time.Duration
}

type Provider struct {
	baseURL     string
	token       string
	environment string
	senderID    string
	client      *http.Client
}

type requestBody struct {
	To       string `json:"to"`
	Text     string `json:"text"`
	SenderID string `json:"sender_id,omitempty"`
}

type responseBody struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Livemode    *bool  `json:"livemode"`
	Error       struct {
		Code string `json:"code"`
	} `json:"error"`
	Detail struct {
		Code string `json:"code"`
	} `json:"detail"`
	Code string `json:"code"`
}

func New(configuration Configuration) (*Provider, error) {
	apiURL, err := url.Parse(strings.TrimSpace(configuration.APIURL))
	if err != nil || apiURL.Scheme != "https" || apiURL.Hostname() != "sms.esmsafrica.io" ||
		apiURL.User != nil || apiURL.RawQuery != "" || apiURL.Fragment != "" ||
		(apiURL.Path != "" && apiURL.Path != "/") {
		return nil, errors.New("ESMS_API_URL doit être https://sms.esmsafrica.io")
	}
	token := strings.TrimSpace(configuration.Token)
	if token == "" {
		return nil, errors.New("ESMS_TOKEN est requis")
	}
	environment := strings.ToLower(strings.TrimSpace(configuration.Environment))
	if environment != "test" && environment != "live" {
		return nil, errors.New("ESMS_ENVIRONMENT doit être test ou live")
	}
	if environment == "test" && !strings.HasPrefix(token, "esms_test_") {
		return nil, errors.New("une clé eSMS de test est requise en environnement test")
	}
	if environment == "live" && !strings.HasPrefix(token, "esms_live_") {
		return nil, errors.New("une clé eSMS LIVE est requise en environnement live")
	}
	timeout := configuration.Timeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	return newProvider(apiURL.String(), token, environment, strings.TrimSpace(configuration.SenderID), &http.Client{
		Timeout: timeout,
	})
}

func newProvider(baseURL, token, environment, senderID string, client *http.Client) (*Provider, error) {
	if client == nil {
		return nil, errors.New("le client HTTP eSMS est requis")
	}
	return &Provider{
		baseURL:     strings.TrimRight(baseURL, "/"),
		token:       token,
		environment: environment,
		senderID:    senderID,
		client:      client,
	}, nil
}

func (p *Provider) Send(ctx context.Context, request sms.Request) (sms.Response, error) {
	if p == nil || p.token == "" || p.client == nil {
		return sms.Response{}, errors.New("le fournisseur SMS eSMS n'est pas configuré")
	}
	if (p.environment == "test" && !strings.HasPrefix(p.token, "esms_test_")) ||
		(p.environment == "live" && !strings.HasPrefix(p.token, "esms_live_")) {
		return sms.Response{}, errors.New("la clé eSMS ne correspond pas à l'environnement configuré")
	}
	if request.To == "" || request.Text == "" {
		return sms.Response{}, errors.New("le numéro et le contenu du SMS sont requis")
	}
	senderID := strings.TrimSpace(request.Sender)
	if senderID == "" {
		senderID = p.senderID
	}

	payload, err := json.Marshal(requestBody{
		To:       request.To,
		Text:     request.Text,
		SenderID: senderID,
	})
	if err != nil {
		return sms.Response{}, fmt.Errorf("encoder la requête eSMS: %w", err)
	}
	httpRequest, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		p.baseURL+"/api/messages/send",
		bytes.NewReader(payload),
	)
	if err != nil {
		return sms.Response{}, fmt.Errorf("construire la requête eSMS: %w", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+p.token)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")

	response, err := p.client.Do(httpRequest)
	if err != nil {
		return sms.Response{}, fmt.Errorf("requête eSMS impossible: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return sms.Response{}, fmt.Errorf("lire la réponse eSMS: %w", err)
	}
	if len(body) > maxResponseBytes {
		return sms.Response{}, errors.New("la réponse eSMS dépasse la taille maximale")
	}

	var decoded responseBody
	if err := json.Unmarshal(body, &decoded); err != nil {
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return sms.Response{}, &sms.ProviderError{StatusCode: response.StatusCode}
		}
		return sms.Response{}, errors.New("la réponse eSMS est invalide")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		code := decoded.Error.Code
		if code == "" {
			code = decoded.Detail.Code
		}
		if code == "" {
			code = decoded.Code
		}
		return sms.Response{}, &sms.ProviderError{StatusCode: response.StatusCode, Code: code}
	}
	if decoded.ID == "" || (decoded.Status != "queued" && decoded.Status != "submitted") {
		return sms.Response{}, errors.New("eSMS n'a pas confirmé la mise en file du SMS")
	}
	if p.environment == "test" &&
		(decoded.Environment == "live" || (decoded.Livemode != nil && *decoded.Livemode)) {
		return sms.Response{}, errors.New("eSMS a signalé un environnement LIVE pour une requête de test")
	}

	return sms.Response{
		ID:          decoded.ID,
		Status:      decoded.Status,
		Environment: decoded.Environment,
		Livemode:    decoded.Livemode,
	}, nil
}
