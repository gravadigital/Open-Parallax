package auth

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// fakeSessionStore answers SessionsValidFrom from a map, or fails with err.
type fakeSessionStore struct {
	validFrom map[uuid.UUID]*time.Time
	err       error
	reads     int
}

func (s *fakeSessionStore) SessionsValidFrom(userID uuid.UUID) (*time.Time, bool, error) {
	s.reads++
	if s.err != nil {
		return nil, false, s.err
	}
	v, ok := s.validFrom[userID]
	return v, ok, nil
}

func useSessionStore(t *testing.T, s SessionStore) {
	t.Helper()
	SetSessionStore(s)
	t.Cleanup(func() { SetSessionStore(nil) })
}

// signedLegacy signs a session as the api did before #639: issued-at in whole seconds only.
func signedLegacy(t *testing.T, uid uuid.UUID, issued time.Time) string {
	t.Helper()
	claims := &Claims{
		UserID: uid.String(),
		Email:  "ana@example.com",
		Role:   participant.RoleParticipant,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(issued.Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(issued),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	require.NoError(t, err)
	return s
}

func TestSessionValidity(t *testing.T) {
	t.Run("[GAR-20][ACC-E13] a session issued before the account's last credential change answers 401 UNAUTHORIZED", func(t *testing.T) {
		uid := uuid.New()
		old, err := GenerateToken(uid, "ana@example.com", participant.RoleParticipant)
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond)
		changed := time.Now()
		store := &fakeSessionStore{validFrom: map[uuid.UUID]*time.Time{uid: &changed}}
		useSessionStore(t, store)

		w := doProbe(probeRouter(JWTAuthMiddleware()), "Bearer "+old)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Body.String(), `"error":"UNAUTHORIZED"`)
		assert.Contains(t, w.Body.String(), `"message"`)
		assert.Equal(t, 1, store.reads, "the moment is read from the store on the request")
	})

	t.Run("[GAR-20] a session issued right after the change is valid, even within the same second", func(t *testing.T) {
		uid := uuid.New()
		changed := time.Now()
		useSessionStore(t, &fakeSessionStore{validFrom: map[uuid.UUID]*time.Time{uid: &changed}})
		fresh, err := GenerateToken(uid, "ana@example.com", participant.RoleParticipant)
		require.NoError(t, err)

		w := doProbe(probeRouter(JWTAuthMiddleware()), "Bearer "+fresh)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("[GAR-20] an account whose credential never changed keeps every session", func(t *testing.T) {
		uid := uuid.New()
		useSessionStore(t, &fakeSessionStore{validFrom: map[uuid.UUID]*time.Time{uid: nil}})
		tok, err := GenerateToken(uid, "ana@example.com", participant.RoleParticipant)
		require.NoError(t, err)

		w := doProbe(probeRouter(JWTAuthMiddleware()), "Bearer "+tok)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("[GAR-20] a session issued before the deploy (no millisecond claim) is compared by its second", func(t *testing.T) {
		uid := uuid.New()
		legacy := signedLegacy(t, uid, time.Now().Add(-time.Minute))
		changed := time.Now().Add(-30 * time.Second)
		useSessionStore(t, &fakeSessionStore{validFrom: map[uuid.UUID]*time.Time{uid: &changed}})

		w := doProbe(probeRouter(JWTAuthMiddleware()), "Bearer "+legacy)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("[GAR-20] with an optional session, an invalidated one is anonymous", func(t *testing.T) {
		uid := uuid.New()
		old, err := GenerateToken(uid, "ana@example.com", participant.RoleParticipant)
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond)
		changed := time.Now()
		useSessionStore(t, &fakeSessionStore{validFrom: map[uuid.UUID]*time.Time{uid: &changed}})

		w := doProbe(probeRouter(OptionalJWTAuthMiddleware()), "Bearer "+old)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"has_user":false`)
	})

	t.Run("[ACC-E14] a failure reading the account answers 500 DB_ERROR", func(t *testing.T) {
		useSessionStore(t, &fakeSessionStore{err: errors.New("connection refused")})
		tok, err := GenerateToken(uuid.New(), "ana@example.com", participant.RoleParticipant)
		require.NoError(t, err)

		w := doProbe(probeRouter(JWTAuthMiddleware()), "Bearer "+tok)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Contains(t, w.Body.String(), `"code":"DB_ERROR"`)
	})
}
