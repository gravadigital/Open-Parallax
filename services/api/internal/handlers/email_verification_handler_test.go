package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// fakeMailer stands in for the SMTP server: it records the verification emails or fails them.
// The password reset emails are sent outside the request (ACC-05), so it is safe for goroutines.
type fakeMailer struct {
	mu      sync.Mutex
	enabled bool
	sendErr error
	sent    []sentVerification
	// resetURLs are the links of the password reset emails sent, in order.
	resetURLs []string
	// resetErr fails every password reset email; resetGate, when set, holds each one until it is closed.
	resetErr  error
	resetGate chan struct{}
	// resetTried is signaled after every password reset email, sent or failed.
	resetTried chan struct{}
}

type sentVerification struct {
	to, url  string
	ttlHours int
}

func (m *fakeMailer) Enabled() bool { return m.enabled }

func (m *fakeMailer) SendEmailVerification(to, verifyURL string, ttlHours int) error {
	if m.sendErr != nil {
		return m.sendErr
	}
	m.sent = append(m.sent, sentVerification{to: to, url: verifyURL, ttlHours: ttlHours})
	return nil
}

func (m *fakeMailer) SendPasswordResetEmail(_, resetURL string) error {
	if m.resetGate != nil {
		<-m.resetGate
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	defer func() { m.tried() <- struct{}{} }()
	if m.resetErr != nil {
		return m.resetErr
	}
	m.resetURLs = append(m.resetURLs, resetURL)
	return nil
}

// tried returns the channel of attempted password reset emails; call it with mu held.
func (m *fakeMailer) tried() chan struct{} {
	if m.resetTried == nil {
		m.resetTried = make(chan struct{}, 64)
	}
	return m.resetTried
}

// waitResetEmail waits until a password reset email was attempted (sent or failed) and returns
// the links sent so far.
func (m *fakeMailer) waitResetEmail(t *testing.T) []string {
	t.Helper()
	m.mu.Lock()
	ch := m.tried()
	m.mu.Unlock()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("no password reset email was attempted")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.resetURLs...)
}

// tokenOf extracts the token of a verification URL.
func tokenOf(t *testing.T, verifyURL string) string {
	t.Helper()
	u, err := url.Parse(verifyURL)
	require.NoError(t, err)
	assert.Equal(t, "/verify-email", u.Path)
	tok := u.Query().Get("token")
	require.NotEmpty(t, tok)
	return tok
}

type verificationSet struct {
	*testUserHandlerSet
	mailer *fakeMailer
	clock  time.Time
}

func newVerificationSet(enabled bool) *verificationSet {
	s := &verificationSet{testUserHandlerSet: newTestUserHandlerSet(), mailer: &fakeMailer{enabled: enabled}}
	cfg := &config.Config{}
	cfg.Server.FrontendURL = "https://web.example"
	cfg.EmailVerification.TTLHours = 24
	cfg.EmailVerification.ResendIntervalSeconds = 60
	s.handler.config = cfg
	s.handler.emailService = s.mailer
	s.clock = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	s.handler.now = func() time.Time { return s.clock }
	return s
}

func (s *verificationSet) signUp(t *testing.T, email string) *participant.User {
	t.Helper()
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
		map[string]interface{}{"name": "Ana", "email": email, "password": "supersecret"})
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	u, err := s.userRepo.GetByEmail(email)
	require.NoError(t, err)
	return u
}

func (s *verificationSet) verify(t *testing.T, token string) map[string]interface{} {
	t.Helper()
	w := performRequest(t, http.MethodPost, s.handler.VerifyEmail, nil, "", map[string]interface{}{"token": token})
	body := jsonBody(t, w)
	body["status"] = float64(w.Code)
	return body
}

func (s *verificationSet) resend(t *testing.T, u *participant.User) (int, map[string]interface{}, http.Header) {
	t.Helper()
	w := performAs(t, http.MethodPost, s.handler.ResendEmailVerification, nil, "", nil, u.ID, participant.RoleParticipant)
	return w.Code, jsonBody(t, w), w.Header()
}

func TestCreateUserSendsTheVerificationLink(t *testing.T) {
	t.Run("[ACC-01][NOT-12] the account is created with its session and its email unverified, and the link reaches the owner of the email", func(t *testing.T) {
		s := newVerificationSet(true)
		w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "supersecret"})

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.NotEmpty(t, resp["token"])
		assert.Equal(t, false, resp["user"].(map[string]interface{})["email_verified"])

		require.Len(t, s.mailer.sent, 1)
		assert.Equal(t, "ana@example.com", s.mailer.sent[0].to)
		assert.Equal(t, 24, s.mailer.sent[0].ttlHours)
		assert.True(t, strings.HasPrefix(s.mailer.sent[0].url, "https://web.example/verify-email?token="))
		token := tokenOf(t, s.mailer.sent[0].url)

		created, err := s.userRepo.GetByEmail("ana@example.com")
		require.NoError(t, err)
		assert.False(t, created.IsEmailVerified())
		require.NotNil(t, created.EmailVerificationTokenHash)
		assert.NotEqual(t, token, *created.EmailVerificationTokenHash, "only the hash of the token is stored")
		assert.Equal(t, participant.HashEmailVerificationToken(token), *created.EmailVerificationTokenHash)
		assert.Equal(t, s.clock.Add(24*time.Hour), *created.EmailVerificationExpiresAt)
	})

	t.Run("[ACC-E21][GAR-21] with emails enabled, a verification email that cannot be sent answers 500 EMAIL_SEND_ERROR and the account is not created", func(t *testing.T) {
		s := newVerificationSet(true)
		s.mailer.sendErr = errors.New("smtp: connection refused")
		w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "supersecret"})

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "EMAIL_SEND_ERROR", jsonBody(t, w)["code"])
		assert.Empty(t, jsonBody(t, w)["token"])
		_, err := s.userRepo.GetByEmail("ana@example.com")
		assert.Error(t, err, "the account is not created")
	})

	t.Run("[NOT-11] with emails disabled the account is created unverified and nothing is sent", func(t *testing.T) {
		s := newVerificationSet(false)
		u := s.signUp(t, "ana@example.com")
		assert.False(t, u.IsEmailVerified())
		assert.Nil(t, u.EmailVerificationTokenHash)
		assert.Empty(t, s.mailer.sent)
	})
}

func TestVerifyEmail(t *testing.T) {
	t.Run("[ACC-13] the link verifies the email, serves once and does not touch the sessions", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		token := tokenOf(t, s.mailer.sent[0].url)

		resp := s.verify(t, token)
		assert.Equal(t, float64(http.StatusOK), resp["status"])
		assert.Equal(t, u.ID.String(), resp["user_id"])
		assert.True(t, u.IsEmailVerified())
		assert.Nil(t, u.SessionsValidFrom, "verifying does not invalidate sessions (DEC-18)")

		again := s.verify(t, token)
		assert.Equal(t, float64(http.StatusBadRequest), again["status"])
		assert.Equal(t, "INVALID_VERIFICATION_TOKEN", again["code"], "the link serves only once")
	})

	t.Run("[ACC-13][ACC-E18] the link expires after the verification link TTL: 400 EXPIRED_VERIFICATION_TOKEN", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		token := tokenOf(t, s.mailer.sent[0].url)

		s.clock = s.clock.Add(24 * time.Hour)
		resp := s.verify(t, token)
		assert.Equal(t, float64(http.StatusBadRequest), resp["status"])
		assert.Equal(t, "EXPIRED_VERIFICATION_TOKEN", resp["code"])
		assert.False(t, u.IsEmailVerified())
	})

	t.Run("[ACC-E17] a link that does not exist answers 400 INVALID_VERIFICATION_TOKEN", func(t *testing.T) {
		s := newVerificationSet(true)
		resp := s.verify(t, strings.Repeat("ab", 32))
		assert.Equal(t, float64(http.StatusBadRequest), resp["status"])
		assert.Equal(t, "INVALID_VERIFICATION_TOKEN", resp["code"])
	})

	t.Run("[ACC-E1] a request without a token, or with one that is not 64 hexadecimal characters, answers 400 INVALID_PAYLOAD", func(t *testing.T) {
		s := newVerificationSet(true)
		for _, body := range []map[string]interface{}{
			{},
			{"token": strings.Repeat("a", 63)},
			{"token": strings.Repeat("a", 65)},
			{"token": strings.Repeat("a", 1_000_000)},
			{"token": strings.Repeat("z", 64)},
			{"token": "0x" + strings.Repeat("a", 62)},
			{"token": "0X" + strings.Repeat("a", 62)},
		} {
			w := performRequest(t, http.MethodPost, s.handler.VerifyEmail, nil, "", body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
		}
	})
}

func TestResendEmailVerification(t *testing.T) {
	t.Run("[ACC-14] an unverified account gets a new link within the request, which leaves the previous one without effect", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		first := tokenOf(t, s.mailer.sent[0].url)

		s.clock = s.clock.Add(time.Minute)
		status, _, _ := s.resend(t, u)
		require.Equal(t, http.StatusOK, status)
		require.Len(t, s.mailer.sent, 2)
		assert.Equal(t, "ana@example.com", s.mailer.sent[1].to)
		second := tokenOf(t, s.mailer.sent[1].url)
		assert.NotEqual(t, first, second)

		assert.Equal(t, "INVALID_VERIFICATION_TOKEN", s.verify(t, first)["code"], "the previous link no longer works")
		assert.Equal(t, float64(http.StatusOK), s.verify(t, second)["status"])
	})

	t.Run("[ACC-14][ACC-E19] another link before the interval answers 429 VERIFICATION_EMAIL_TOO_SOON with the seconds left, and nothing is sent", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")

		s.clock = s.clock.Add(45 * time.Second)
		status, body, header := s.resend(t, u)
		assert.Equal(t, http.StatusTooManyRequests, status)
		assert.Equal(t, "VERIFICATION_EMAIL_TOO_SOON", body["code"])
		assert.Equal(t, float64(15), body["retry_after_seconds"])
		assert.Equal(t, "15", header.Get("Retry-After"))
		assert.Len(t, s.mailer.sent, 1, "nothing is sent")
	})

	t.Run("[ACC-E20] with the email already verified it answers 409 EMAIL_ALREADY_VERIFIED and sends nothing", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		s.verify(t, tokenOf(t, s.mailer.sent[0].url))

		s.clock = s.clock.Add(time.Hour)
		status, body, _ := s.resend(t, u)
		assert.Equal(t, http.StatusConflict, status)
		assert.Equal(t, "EMAIL_ALREADY_VERIFIED", body["code"])
		assert.Len(t, s.mailer.sent, 1)
	})

	t.Run("[ACC-E21] a link that cannot be sent answers 500 EMAIL_SEND_ERROR and the previous link keeps working", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		first := tokenOf(t, s.mailer.sent[0].url)

		s.clock = s.clock.Add(time.Minute)
		s.mailer.sendErr = errors.New("smtp: 451 try again")
		status, body, _ := s.resend(t, u)
		assert.Equal(t, http.StatusInternalServerError, status)
		assert.Equal(t, "EMAIL_SEND_ERROR", body["code"])
		assert.Equal(t, float64(http.StatusOK), s.verify(t, first)["status"])
	})

	t.Run("[ACC-E22] with emails disabled it answers 503 EMAIL_DISABLED and sends nothing", func(t *testing.T) {
		s := newVerificationSet(false)
		u := s.signUp(t, "ana@example.com")
		status, body, _ := s.resend(t, u)
		assert.Equal(t, http.StatusServiceUnavailable, status)
		assert.Equal(t, "EMAIL_DISABLED", body["code"])
		assert.Empty(t, s.mailer.sent)
	})
}

func TestResendEmailVerificationReadFailure(t *testing.T) {
	t.Run("[ACC-E14] a failure reading the account of the session answers 500 DB_ERROR and sends nothing", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		s.userRepo.getByIDErr = errors.New("connection refused")
		s.clock = s.clock.Add(time.Hour)
		status, body, _ := s.resend(t, u)
		assert.Equal(t, http.StatusInternalServerError, status)
		assert.Equal(t, "DB_ERROR", body["code"])
		assert.Len(t, s.mailer.sent, 1)
	})
}

func TestEmailVerifiedOtherwise(t *testing.T) {
	t.Run("[ACC-06][ACC-15][INV-15] defining the password with the reset link verifies the email and invalidates the open sessions", func(t *testing.T) {
		s := newVerificationSet(true)
		u := participant.NewParticipant("Ana", "", "ana@example.com") // created by an event sign-up: no password
		token, err := u.GeneratePasswordResetToken()
		require.NoError(t, err)
		s.userRepo.addUser(u)
		s.userRepo.resetTokenIndex[participant.HashPasswordResetToken(token)] = u

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "",
			map[string]interface{}{"token": token, "password": "newpassword123"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.True(t, u.CheckPassword("newpassword123"))
		assert.True(t, u.IsEmailVerified())
		require.NotNil(t, u.SessionsValidFrom)
		assert.Equal(t, s.clock, *u.SessionsValidFrom)
	})

	t.Run("[ACC-03][ACC-15] an account created with Google has its email verified", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-1", Email: "new@example.com", Name: "New"}, nil
		}
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "",
			map[string]interface{}{"token": "t", "username": "newperson"})
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Equal(t, true, jsonBody(t, w)["user"].(map[string]interface{})["email_verified"])
		created, err := s.userRepo.GetByEmail("new@example.com")
		require.NoError(t, err)
		assert.True(t, created.IsEmailVerified())
	})

	t.Run("[ACC-04][ACC-15][INV-15] linking Google by the email verifies it and invalidates the sessions issued before", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		existing := participant.NewParticipant("Ana", "", "ana@example.com")
		require.NoError(t, existing.SetPassword("someone-elses"))
		s.userRepo.addUser(existing)
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-2", Email: "ana@example.com", Name: "Ana"}, nil
		}
		before := time.Now()
		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "t"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, true, jsonBody(t, w)["user"].(map[string]interface{})["email_verified"])
		assert.True(t, existing.IsEmailVerified())
		require.NotNil(t, existing.SessionsValidFrom)
		assert.False(t, existing.SessionsValidFrom.Before(before))
	})

	t.Run("[ACC-02] signing in says whether the email is verified", func(t *testing.T) {
		s := newVerificationSet(true)
		u := s.signUp(t, "ana@example.com")
		login := func() bool {
			w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "",
				map[string]interface{}{"email": "ana@example.com", "password": "supersecret"})
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			return jsonBody(t, w)["user"].(map[string]interface{})["email_verified"].(bool)
		}
		assert.False(t, login())
		s.verify(t, tokenOf(t, s.mailer.sent[0].url))
		assert.True(t, login())
		_ = u
	})
}
