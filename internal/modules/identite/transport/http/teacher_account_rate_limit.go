package http

import (
	"fmt"
	"math"
	"net"
	stdhttp "net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxTeacherRegistrationRateLimitEntries = 10000

type teacherRegistrationAttempt struct {
	count   int
	resetAt time.Time
}

type TeacherAccountRateLimiter struct {
	mu                sync.Mutex
	attempts          map[string]teacherRegistrationAttempt
	limit             int
	window            time.Duration
	now               func() time.Time
	trustForwardedFor bool
	calls             uint64
}

func NewTeacherAccountRateLimiter(limit int, window time.Duration, trustForwardedFor bool) (*TeacherAccountRateLimiter, error) {
	if limit < 1 {
		return nil, fmt.Errorf("la limite d'inscriptions professeur doit être positive")
	}
	if window <= 0 {
		return nil, fmt.Errorf("la fenêtre de limitation doit être positive")
	}
	return &TeacherAccountRateLimiter{
		attempts:          make(map[string]teacherRegistrationAttempt),
		limit:             limit,
		window:            window,
		now:               time.Now,
		trustForwardedFor: trustForwardedFor,
	}, nil
}

func (l *TeacherAccountRateLimiter) Middleware(next stdhttp.Handler) stdhttp.Handler {
	return l.MiddlewareWithErrorCode(next, "teacher_registration_rate_limited")
}

func (l *TeacherAccountRateLimiter) MiddlewareWithErrorCode(next stdhttp.Handler, errorCode string) stdhttp.Handler {
	return stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if allowed, retryAfter := l.allow(requestClientAddress(r, l.trustForwardedFor)); !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeAccountError(w, stdhttp.StatusTooManyRequests, errorCode)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *TeacherAccountRateLimiter) allow(clientAddress string) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.calls++
	if l.calls%256 == 0 || len(l.attempts) >= maxTeacherRegistrationRateLimitEntries {
		for address, attempt := range l.attempts {
			if !attempt.resetAt.After(now) {
				delete(l.attempts, address)
			}
		}
	}

	attempt, exists := l.attempts[clientAddress]
	if !exists || !attempt.resetAt.After(now) {
		if !exists && len(l.attempts) >= maxTeacherRegistrationRateLimitEntries {
			return false, l.window
		}
		attempt = teacherRegistrationAttempt{resetAt: now.Add(l.window)}
	}
	if attempt.count >= l.limit {
		return false, attempt.resetAt.Sub(now)
	}
	attempt.count++
	l.attempts[clientAddress] = attempt
	return true, 0
}

func requestClientAddress(r *stdhttp.Request, trustForwardedFor bool) string {
	if forwardedFor := r.Header.Get("X-Forwarded-For"); trustForwardedFor && forwardedFor != "" {
		addresses := strings.Split(forwardedFor, ",")
		// In the supported Caddy deployment, Caddy appends the peer address.
		if address := strings.TrimSpace(addresses[len(addresses)-1]); address != "" {
			if host, _, err := net.SplitHostPort(address); err == nil {
				return host
			}
			return address
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
