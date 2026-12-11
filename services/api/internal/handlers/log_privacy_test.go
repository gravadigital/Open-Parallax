package handlers

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// The api logs never carry an email address: a known account is logged by its id, an unknown or
// refused one by nothing (#646).
func TestAccountOperations_LogNoEmail(t *testing.T) {
	const email = "ana@example.com"

	t.Run("[646-AC-01] a refused login logs no identifier of the attempted account", func(t *testing.T) {
		s := newVerificationSet(true)
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", email))

		w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "",
			map[string]interface{}{"email": email, "password": "wrong-password"})
		require.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
		assert.Contains(t, logs.String(), "authentication failed")
		assert.NotContains(t, logs.String(), email)
		assert.NotContains(t, logs.String(), "ana@")
	})

	t.Run("[646-AC-01] a successful login logs the user_id, not the email", func(t *testing.T) {
		s := newVerificationSet(true)
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		u := participant.NewParticipant("Ana", "User", email)
		u.ID = uuid.New()
		require.NoError(t, u.SetPassword("supersecret"))
		s.userRepo.addUser(u)

		w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "",
			map[string]interface{}{"email": email, "password": "supersecret"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Contains(t, logs.String(), u.ID.String())
		assert.NotContains(t, logs.String(), email)
	})

	t.Run("[646-AC-01] registering, also with an email that already has an account, logs no email", func(t *testing.T) {
		s := newVerificationSet(true)
		logs := &logCapture{}
		s.handler.log = log.New(logs)

		w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": email, "password": "supersecret"})
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		again := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": email, "password": "supersecret"})
		require.Equal(t, http.StatusConflict, again.Code, again.Body.String())
		assert.Contains(t, logs.String(), "user created")
		assert.Contains(t, logs.String(), "existing email")
		assert.NotContains(t, logs.String(), email)
	})

	t.Run("[646-AC-01] a recovery request for an unknown email logs no email", func(t *testing.T) {
		s := newVerificationSet(true)
		logs := &logCapture{}
		s.handler.log = log.New(logs)

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "",
			map[string]interface{}{"email": "ghost@example.com"})
		s.handler.waitRecoveries()
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.NotContains(t, logs.String(), "ghost@example.com")
	})

	t.Run("[646-AC-01] a failed recovery email keeps its line and its user_id, without the email", func(t *testing.T) {
		s := newVerificationSet(true)
		s.mailer.resetErr = assert.AnError
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		u := participant.NewParticipant("Ana", "User", email)
		u.ID = uuid.New()
		s.userRepo.addUser(u)

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": email})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Eventually(t, func() bool { return strings.Contains(logs.String(), "failed to send password reset email") },
			5*time.Second, 10*time.Millisecond)
		s.handler.waitRecoveries()
		assert.Contains(t, logs.String(), u.ID.String())
		assert.NotContains(t, logs.String(), email)
	})

	t.Run("[646-AC-01] registering in an event logs the user_id, not the email nor the name", func(t *testing.T) {
		s := newTestEventHandlerSet()
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		luz := verifiedParticipant(s.userRepo, "Luz Pérez", "luz@example.com")

		w := register(t, s, e.ID, luz.ID.String(), nil)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Contains(t, logs.String(), "participant registered successfully")
		assert.Contains(t, logs.String(), luz.ID.String())
		assert.NotContains(t, logs.String(), "luz@example.com")
		assert.NotContains(t, logs.String(), "Luz")
	})

	t.Run("[646-AC-01] google sign-in and registration log the user_id, never the email nor the chosen name", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-1", Email: email, Name: "Ana Google"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "t"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		w = performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", map[string]interface{}{"token": "t", "username": "Ana Chosen"})
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		w = performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "t"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "existing_user", jsonBody(t, w)["status"])

		assert.Contains(t, logs.String(), "google user registered")
		assert.Contains(t, logs.String(), "existing google user authenticated")
		assert.NotContains(t, logs.String(), email)
		assert.NotContains(t, logs.String(), "Ana Chosen")
		assert.NotContains(t, logs.String(), "Ana Google")
	})
}
