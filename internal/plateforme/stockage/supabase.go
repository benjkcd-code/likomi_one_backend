package stockage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrFichierIntrouvable   = errors.New("le fichier est introuvable dans le stockage")
	ErrStockageIndisponible = errors.New("le stockage est indisponible")
	// ErrTypeMIMERefuse signale un refus du bucket pour un type MIME absent de
	// sa liste blanche. C'est un refus de contenu, pas une panne : il doit être
	// présenté à l'utilisateur, pas mappé en 500.
	ErrTypeMIMERefuse        = errors.New("le stockage refuse ce type de fichier")
	ErrFichierTropVolumineux = errors.New("le fichier dépasse la taille maximale du stockage")
)

// Supabase est l'adaptateur du stockage privé Supabase Storage.
//
// Le bucket reste privé : les fichiers ne sont accessibles qu'avec une URL
// signée de courte durée, jamais avec une URL publique.
type Supabase struct {
	baseURL string
	bucket  string
	cle     string
	client  *http.Client
	timeout time.Duration
}

type erreurStatutHTTP struct {
	codeHTTP   int
	codeErreur string
	classe     string
}

func (e erreurStatutHTTP) Error() string {
	return fmt.Sprintf("le stockage a refusé le fichier: statut %d", e.codeHTTP)
}

func (e erreurStatutHTTP) StorageHTTPStatus() int { return e.codeHTTP }

func (e erreurStatutHTTP) StorageErrorCode() string { return e.codeErreur }

func (e erreurStatutHTTP) StorageErrorClass() string { return e.classe }

func NewSupabase(baseURL, bucket, cle string) (*Supabase, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	bucket = strings.TrimSpace(bucket)
	cle = strings.TrimSpace(cle)
	if baseURL == "" {
		return nil, errors.New("l'URL Supabase est requise")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, errors.New("l'URL Supabase est invalide")
	}
	if bucket == "" {
		return nil, errors.New("le bucket de stockage est requis")
	}
	if cle == "" {
		return nil, errors.New("la clé service_role Supabase est requise")
	}
	return &Supabase{
		baseURL: baseURL,
		bucket:  bucket,
		cle:     cle,
		client:  &http.Client{Timeout: 30 * time.Second},
		timeout: 30 * time.Second,
	}, nil
}

func (s *Supabase) Bucket() string { return s.bucket }

func (s *Supabase) Enregistrer(ctx context.Context, fichier Fichier, contenu io.Reader) error {
	adresse := fmt.Sprintf(
		"%s/storage/v1/object/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeKey(fichier.Cle),
	)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, adresse, contenu)
	if err != nil {
		return fmt.Errorf("préparer l'envoi du fichier: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+s.cle)
	request.Header.Set("apikey", s.cle)
	request.Header.Set("x-upsert", "false")
	if fichier.TypeMIME != "" {
		request.Header.Set("Content-Type", fichier.TypeMIME)
	}
	if fichier.TailleOctets > 0 {
		request.ContentLength = fichier.TailleOctets
	}

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return erreurRefusEnvoi(response)
	}
	return nil
}

// erreurRefusEnvoi traduit le refus d'un envoi. Un type MIME hors liste blanche
// ou un fichier trop gros sont des refus de contenu : le client doit pouvoir
// afficher un message utile au lieu d'une erreur serveur générique.
func erreurRefusEnvoi(response *http.Response) error {
	corps, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
	message := strings.ToLower(string(corps))
	switch {
	case response.StatusCode == http.StatusUnsupportedMediaType,
		response.StatusCode == http.StatusBadRequest && strings.Contains(message, "mime"):
		return fmt.Errorf("%w: statut %d", ErrTypeMIMERefuse, response.StatusCode)
	case response.StatusCode == http.StatusRequestEntityTooLarge,
		response.StatusCode == http.StatusBadRequest && strings.Contains(message, "size"):
		return fmt.Errorf("%w: statut %d", ErrFichierTropVolumineux, response.StatusCode)
	default:
		var details struct {
			Code    string `json:"code"`
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(corps, &details)
		return erreurStatutHTTP{
			codeHTTP:   response.StatusCode,
			codeErreur: safeStorageErrorCode(details.Code, details.Error),
			classe:     classifyStorageError(details.Error + " " + details.Message),
		}
	}
}

func safeStorageErrorCode(codes ...string) string {
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if len(code) == 0 || len(code) > 48 {
			continue
		}
		safe := true
		for _, character := range code {
			if (character < 'a' || character > 'z') &&
				(character < 'A' || character > 'Z') &&
				(character < '0' || character > '9') &&
				character != '_' && character != '-' {
				safe = false
				break
			}
		}
		if safe {
			return code
		}
	}
	return ""
}

func classifyStorageError(message string) string {
	message = strings.ToLower(message)
	switch {
	case strings.Contains(message, "bucket"):
		return "bucket"
	case strings.Contains(message, "key"):
		return "object_key"
	case strings.Contains(message, "content-length"),
		strings.Contains(message, "content length"):
		return "content_length"
	case strings.Contains(message, "content-type"),
		strings.Contains(message, "content type"):
		return "content_type"
	case strings.Contains(message, "auth"),
		strings.Contains(message, "permission"),
		strings.Contains(message, "jwt"):
		return "authorization"
	case strings.Contains(message, "duplicate"),
		strings.Contains(message, "already exists"):
		return "duplicate"
	case strings.Contains(message, "invalid"):
		return "invalid_request"
	default:
		return ""
	}
}

func (s *Supabase) Ouvrir(ctx context.Context, cle string) (io.ReadCloser, error) {
	adresse := fmt.Sprintf(
		"%s/storage/v1/object/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeKey(cle),
	)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return nil, fmt.Errorf("préparer la lecture du fichier: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+s.cle)
	request.Header.Set("apikey", s.cle)

	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	if response.StatusCode == http.StatusNotFound {
		response.Body.Close()
		return nil, ErrFichierIntrouvable
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("le stockage a refusé la lecture: statut %d", response.StatusCode)
	}
	return response.Body, nil
}

func (s *Supabase) Supprimer(ctx context.Context, cle string) error {
	adresse := fmt.Sprintf(
		"%s/storage/v1/object/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
	)
	corps, err := json.Marshal(map[string][]string{"prefixes": {cle}})
	if err != nil {
		return fmt.Errorf("préparer la suppression du fichier: %w", err)
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodDelete,
		adresse,
		bytes.NewReader(corps),
	)
	if err != nil {
		return fmt.Errorf("préparer la suppression du fichier: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+s.cle)
	request.Header.Set("apikey", s.cle)
	request.Header.Set("Content-Type", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNotFound {
		return fmt.Errorf("le stockage a refusé la suppression: statut %d", response.StatusCode)
	}
	return nil
}

func (s *Supabase) URLTemporaire(ctx context.Context, cle string, duree time.Duration) (string, error) {
	if duree <= 0 {
		return "", errors.New("la durée du lien doit être positive")
	}
	adresse := fmt.Sprintf(
		"%s/storage/v1/object/sign/%s/%s",
		s.baseURL,
		url.PathEscape(s.bucket),
		escapeKey(cle),
	)
	corps, err := json.Marshal(map[string]int64{
		"expiresIn": int64(duree / time.Second),
	})
	if err != nil {
		return "", fmt.Errorf("préparer le lien temporaire: %w", err)
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		adresse,
		bytes.NewReader(corps),
	)
	if err != nil {
		return "", fmt.Errorf("préparer le lien temporaire: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+s.cle)
	request.Header.Set("apikey", s.cle)
	request.Header.Set("Content-Type", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return "", ErrFichierIntrouvable
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("le stockage a refusé le lien: statut %d", response.StatusCode)
	}

	var resultat struct {
		SignedURL  string `json:"signedURL"`
		SignedURL2 string `json:"signedUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&resultat); err != nil {
		return "", fmt.Errorf("lire le lien temporaire: %w", err)
	}
	lien := resultat.SignedURL
	if lien == "" {
		lien = resultat.SignedURL2
	}
	if lien == "" {
		return "", errors.New("le stockage n'a pas renvoyé de lien temporaire")
	}
	if strings.HasPrefix(lien, "http://") || strings.HasPrefix(lien, "https://") {
		return lien, nil
	}
	// Supabase renvoie un chemin relatif (/object/sign/...) : l'URL publique
	// complète passe par /storage/v1.
	return s.baseURL + "/storage/v1/" + strings.TrimPrefix(lien, "/"), nil
}

// AssurerBucket crée le bucket privé s'il n'existe pas et met à jour sa
// configuration technique si elle diffère.
func (s *Supabase) AssurerBucket(ctx context.Context, tailleMax int64, typesMIME []string) error {
	adresse := fmt.Sprintf("%s/storage/v1/bucket/%s", s.baseURL, url.PathEscape(s.bucket))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return fmt.Errorf("préparer la vérification du bucket: %w", err)
	}
	s.authentifier(request)

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	if response.StatusCode == http.StatusOK {
		var existant struct {
			FileSizeLimit    any      `json:"file_size_limit"`
			AllowedMIMETypes []string `json:"allowed_mime_types"`
		}
		decodeErr := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&existant)
		response.Body.Close()
		if decodeErr == nil && !memeConfiguration(existant.FileSizeLimit, existant.AllowedMIMETypes, tailleMax, typesMIME) {
			return s.modifierBucket(ctx, tailleMax, typesMIME)
		}
		return nil
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound && response.StatusCode != http.StatusBadRequest {
		return fmt.Errorf("le stockage a refusé la vérification du bucket: statut %d", response.StatusCode)
	}

	corps, err := json.Marshal(map[string]any{
		"id":                 s.bucket,
		"name":               s.bucket,
		"public":             false,
		"file_size_limit":    strconv.FormatInt(tailleMax, 10),
		"allowed_mime_types": typesMIME,
	})
	if err != nil {
		return fmt.Errorf("préparer la création du bucket: %w", err)
	}
	creation, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("%s/storage/v1/bucket", s.baseURL),
		bytes.NewReader(corps),
	)
	if err != nil {
		return fmt.Errorf("préparer la création du bucket: %w", err)
	}
	s.authentifier(creation)
	creation.Header.Set("Content-Type", "application/json")

	created, err := s.client.Do(creation)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	defer created.Body.Close()
	if created.StatusCode != http.StatusOK && created.StatusCode != http.StatusCreated {
		return fmt.Errorf("le stockage a refusé la création du bucket: statut %d", created.StatusCode)
	}
	return nil
}

func (s *Supabase) authentifier(request *http.Request) {
	request.Header.Set("Authorization", "Bearer "+s.cle)
	request.Header.Set("apikey", s.cle)
}

// modifierBucket aligne la configuration d'un bucket existant sur la
// configuration courante (taille maximale et types MIME autorisés).
func (s *Supabase) modifierBucket(ctx context.Context, tailleMax int64, typesMIME []string) error {
	corps, err := json.Marshal(map[string]any{
		"public":             false,
		"file_size_limit":    strconv.FormatInt(tailleMax, 10),
		"allowed_mime_types": typesMIME,
	})
	if err != nil {
		return fmt.Errorf("préparer la mise à jour du bucket: %w", err)
	}
	adresse := fmt.Sprintf("%s/storage/v1/bucket/%s", s.baseURL, url.PathEscape(s.bucket))
	requete, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		adresse,
		bytes.NewReader(corps),
	)
	if err != nil {
		return fmt.Errorf("préparer la mise à jour du bucket: %w", err)
	}
	s.authentifier(requete)
	requete.Header.Set("Content-Type", "application/json")

	reponse, err := s.client.Do(requete)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStockageIndisponible, err)
	}
	defer reponse.Body.Close()
	if reponse.StatusCode != http.StatusOK && reponse.StatusCode != http.StatusCreated {
		return fmt.Errorf("le stockage a refusé la mise à jour du bucket: statut %d", reponse.StatusCode)
	}
	return nil
}

// memeConfiguration compare la taille maximale et l'ensemble des types MIME,
// indépendamment de leur ordre.
func memeConfiguration(limite any, actuels []string, tailleMax int64, attendus []string) bool {
	if len(actuels) != len(attendus) {
		return false
	}
	vue := make(map[string]struct{}, len(actuels))
	for _, typeMIME := range actuels {
		vue[strings.ToLower(typeMIME)] = struct{}{}
	}
	for _, typeMIME := range attendus {
		if _, existe := vue[strings.ToLower(typeMIME)]; !existe {
			return false
		}
	}
	switch valeur := limite.(type) {
	case float64:
		return int64(valeur) == tailleMax
	case string:
		nombre, err := strconv.ParseInt(valeur, 10, 64)
		return err == nil && nombre == tailleMax
	case nil:
		return false
	default:
		return false
	}
}

func escapeKey(cle string) string {
	parts := strings.Split(strings.TrimPrefix(cle, "/"), "/")
	for index, part := range parts {
		parts[index] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
