package realtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type SupabaseBroadcaster struct {
	baseURL string
	key     string
	client  *http.Client
}

func NewSupabaseBroadcaster(
	baseURL string,
	key string,
) (*SupabaseBroadcaster, error) {
	baseURL = strings.TrimSpace(baseURL)
	key = strings.TrimSpace(key)
	if baseURL == "" || key == "" {
		return nil, errors.New("l’URL Supabase et sa clé sont requises")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.New("l’URL Supabase est invalide")
	}
	return &SupabaseBroadcaster{
		baseURL: strings.TrimRight(baseURL, "/"),
		key:     key,
		client:  &http.Client{Timeout: 5 * time.Second},
	}, nil
}

func (b *SupabaseBroadcaster) PublishClassJoinAccepted(
	ctx context.Context,
	studentID string,
) error {
	return b.publish(
		ctx,
		"student:"+studentID,
		"class_join_accepted",
		`{"status":"active"}`,
	)
}

func (b *SupabaseBroadcaster) PublishClassJoinRequested(
	ctx context.Context,
	classID string,
) error {
	return b.publish(
		ctx,
		"class:"+classID+":join_requests",
		"class_join_requested",
		`{"status":"pending"}`,
	)
}

func (b *SupabaseBroadcaster) PublishClassAnnouncement(
	ctx context.Context,
	classID string,
) error {
	return b.publish(
		ctx,
		"class:"+classID+":announcements",
		"class_announcement_published",
		`{}`,
	)
}

func (b *SupabaseBroadcaster) publish(
	ctx context.Context,
	topic string,
	event string,
	payload string,
) error {
	topic = strings.TrimSpace(topic)
	event = strings.TrimSpace(event)
	if topic == "" || event == "" {
		return errors.New("le topic et l’événement Realtime sont requis")
	}
	topic = url.PathEscape(topic)
	endpoint := b.baseURL + "/realtime/v1/api/broadcast/" + topic +
		"/events/" + url.PathEscape(event)
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewBufferString(payload),
	)
	if err != nil {
		return fmt.Errorf("préparer le message Realtime: %w", err)
	}
	request.Header.Set("apikey", b.key)
	request.Header.Set("Authorization", "Bearer "+b.key)
	request.Header.Set("Content-Type", "application/json")

	response, err := b.client.Do(request)
	if err != nil {
		return fmt.Errorf("envoyer le message Realtime: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK ||
		response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Realtime a répondu avec le statut %d", response.StatusCode)
	}
	return nil
}
