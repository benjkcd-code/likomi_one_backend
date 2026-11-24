package identite

import (
	"testing"
	"time"
)

func TestSessionIsActiveAtUsesPersistedExpiryAndRevocation(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

	active := Session{ExpiresAt: now.Add(time.Second)}
	if !active.IsActiveAt(now) {
		t.Fatal("une session non révoquée dont l'expiration est future doit être active")
	}

	expired := Session{ExpiresAt: now}
	if expired.IsActiveAt(now) {
		t.Fatal("une session expirée ne doit pas être active")
	}

	revokedAt := now.Add(-time.Second)
	revoked := Session{ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt}
	if revoked.IsActiveAt(now) {
		t.Fatal("une session révoquée ne doit pas être active")
	}
}
