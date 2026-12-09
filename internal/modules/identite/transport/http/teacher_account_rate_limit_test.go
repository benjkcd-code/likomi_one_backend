package http

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTeacherAccountRateLimiterReturnsRetryAfterAtLimit(t *testing.T) {
	limiter, err := NewTeacherAccountRateLimiter(2, 15*time.Minute, false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	limiter.now = func() time.Time { return now }
	calls := 0
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	}))

	for attempt := 0; attempt < 2; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
		request.RemoteAddr = "192.0.2.10:12345"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("tentative %d: statut=%d, attendu 204", attempt+1, response.Code)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
	request.RemoteAddr = "192.0.2.10:45678"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests ||
		response.Header().Get("Retry-After") != strconv.Itoa(int((15*time.Minute).Seconds())) ||
		calls != 2 {
		t.Fatalf("limite non respectée: statut=%d Retry-After=%q appels=%d",
			response.Code, response.Header().Get("Retry-After"), calls)
	}

	now = now.Add(15 * time.Minute)
	request = httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
	request.RemoteAddr = "192.0.2.10:12345"
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("la limite devait expirer: statut=%d", response.Code)
	}
}

func TestRateLimiterAllowsEndpointSpecificErrorCode(t *testing.T) {
	limiter, err := NewTeacherAccountRateLimiter(1, time.Minute, false)
	if err != nil {
		t.Fatal(err)
	}
	handler := limiter.MiddlewareWithErrorCode(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
		"consent_rate_limited",
	)
	for attempt := 0; attempt < 2; attempt++ {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/parental-consents/reference", nil)
		request.RemoteAddr = "192.0.2.10:12345"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if attempt == 0 && response.Code != http.StatusNoContent {
			t.Fatalf("première requête refusée: statut=%d", response.Code)
		}
		if attempt == 1 && (response.Code != http.StatusTooManyRequests ||
			!strings.Contains(response.Body.String(), "consent_rate_limited")) {
			t.Fatalf("code de limitation incorrect: statut=%d body=%s", response.Code, response.Body.String())
		}
	}
}

func TestTeacherAccountRateLimiterDoesNotTrustForwardedAddressByDefault(t *testing.T) {
	limiter, err := NewTeacherAccountRateLimiter(1, time.Minute, false)
	if err != nil {
		t.Fatal(err)
	}
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, forwarded := range []string{"198.51.100.1", "198.51.100.2"} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
		request.RemoteAddr = "192.0.2.10:12345"
		request.Header.Set("X-Forwarded-For", forwarded)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent && forwarded == "198.51.100.1" {
			t.Fatalf("première tentative refusée: statut=%d", response.Code)
		}
		if response.Code != http.StatusTooManyRequests && forwarded == "198.51.100.2" {
			t.Fatalf("X-Forwarded-For non fiable a contourné la limite: statut=%d", response.Code)
		}
	}
}

func TestTeacherAccountRateLimiterUsesForwardedAddressOnlyWhenTrusted(t *testing.T) {
	limiter, err := NewTeacherAccountRateLimiter(1, time.Minute, true)
	if err != nil {
		t.Fatal(err)
	}
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, forwarded := range []string{"198.51.100.1", "198.51.100.2"} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/accounts/teachers", nil)
		request.RemoteAddr = "192.0.2.10:12345"
		request.Header.Set("X-Forwarded-For", "203.0.113.8, "+forwarded)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("adresses client distinctes limitées ensemble: statut=%d", response.Code)
		}
	}
}

func TestNewTeacherAccountRateLimiterRejectsInvalidLimits(t *testing.T) {
	for _, test := range []struct {
		limit  int
		window time.Duration
	}{
		{limit: 0, window: time.Minute},
		{limit: 1, window: 0},
	} {
		if _, err := NewTeacherAccountRateLimiter(test.limit, test.window, false); err == nil {
			t.Fatalf("limite invalide acceptée: %+v", test)
		}
	}
}
