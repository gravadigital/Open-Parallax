package handlers

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/email"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testUserHandlerSet bundles the mock dependencies a UserHandler needs.
type testUserHandlerSet struct {
	userRepo       *mockUserRepository
	eventRepo      *mockEventRepository
	attachmentRepo *mockAttachmentRepository
	voteRepo       *mockVoteRepository
	resultsRepo    *mockVotingResultsRepository
	handler        *UserHandler
}

func newTestUserHandlerSet() *testUserHandlerSet {
	s := &testUserHandlerSet{
		userRepo:       newMockUserRepository(),
		eventRepo:      newMockEventRepository(),
		attachmentRepo: newMockAttachmentRepository(),
		voteRepo:       newMockVoteRepository(),
		resultsRepo:    newMockVotingResultsRepository(),
	}
	cfg := &config.Config{}
	s.handler = NewUserHandler(s.userRepo, s.eventRepo, s.attachmentRepo, s.voteRepo, s.resultsRepo, email.NewEmailService(cfg), cfg)
	return s
}

// ---------------------------------------------------------------------------
// CreateUser
// ---------------------------------------------------------------------------

func TestCreateUser_Success(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "supersecret"}
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.NotEmpty(t, resp["token"])

	created, err := s.userRepo.GetByEmail("ana@example.com")
	require.NoError(t, err)
	assert.True(t, created.CheckPassword("supersecret"), "stored password hash must verify against the original password")
	assert.False(t, created.CheckPassword("wrongpassword"))
}

func TestCreateUser_RejectsDuplicateEmail(t *testing.T) {
	s := newTestUserHandlerSet()
	existing := participant.NewParticipant("Existing", "User", "ana@example.com")
	s.userRepo.addUser(existing)

	body := map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "supersecret"}
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "", body)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "EMAIL_ALREADY_EXISTS", jsonBody(t, w)["code"])
}

func TestCreateUser_RejectsShortPassword(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "short"}
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateUser_RejectsInvalidEmail(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"name": "Ana", "email": "not-an-email", "password": "supersecret"}
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestCreateUser_IssuesTokenWithNonNilUserID guards against a subtle real
// gotcha: CreateUser builds `&participant.User{...}` without setting ID, and
// relies on GORM's BeforeCreate hook (participant.User.BeforeCreate) to
// assign a UUID during h.userRepo.Create(user) before the handler reads
// user.ID to mint the JWT. If that hook is ever skipped (a different
// UserRepository implementation, a refactor that calls Create differently),
// the token would silently embed a nil UUID. This test decodes the issued
// token and checks the claim directly rather than trusting the response body.
func TestCreateUser_IssuesTokenWithNonNilUserID(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": "supersecret"}
	w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	token := jsonBody(t, w)["token"].(string)

	claims, err := auth.ValidateToken(token)
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil.String(), claims.UserID)
}

// ---------------------------------------------------------------------------
// AuthenticateUser
// ---------------------------------------------------------------------------

func TestAuthenticateUser_Success(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	require.NoError(t, u.SetPassword("supersecret"))
	s.userRepo.addUser(u)

	body := map[string]interface{}{"email": "ana@example.com", "password": "supersecret"}
	w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "", body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.NotEmpty(t, jsonBody(t, w)["token"])
}

// [ACC-E4] A missing account, a wrong password and an account without a password (Google, or
// created by an event sign-up) get one and the same answer, so nobody learns which emails have an
// account or of which kind (DEC-31).
func TestAuthenticateUser_RejectsWithOneAnswer(t *testing.T) {
	linkedToGoogle := func(s *testUserHandlerSet) {
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		u.ID = uuid.New()
		require.NoError(t, u.SetPassword("attacker-password"))
		s.userRepo.addUser(u)
		_, err := resolveUser(&GoogleProfile{GoogleID: "g-owner", Email: "ana@example.com", Name: "Ana"}, s.userRepo)
		require.NoError(t, err)
	}
	cases := []struct {
		name     string
		arrange  func(s *testUserHandlerSet)
		password string
	}{
		{"[ACC-E4] an email without an account", func(*testUserHandlerSet) {}, "whatever1"},
		{"[ACC-E4] a wrong password", func(s *testUserHandlerSet) {
			u := participant.NewParticipant("Ana", "User", "ana@example.com")
			require.NoError(t, u.SetPassword("supersecret"))
			s.userRepo.addUser(u)
		}, "wrongpassword"},
		{"[ACC-E4] a Google account without a password", func(s *testUserHandlerSet) {
			googleID := "google-123"
			// PasswordHash intentionally left nil, as a real Google-only account would have.
			s.userRepo.addUser(&participant.User{ID: uuid.New(), Name: "Ana", Email: "ana@example.com", Role: participant.RoleParticipant, GoogleID: &googleID})
		}, "anything1"},
		{"[ACC-E4][ACC-04] once Google is linked by the email, the password that was set no longer signs in", linkedToGoogle, "attacker-password"},
		{"[ACC-E4] an account created by an event sign-up, without a password or Google", func(s *testUserHandlerSet) {
			s.userRepo.addUser(participant.NewParticipant("Ana", "", "ana@example.com"))
		}, "anything1"},
	}
	var answers []string
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestUserHandlerSet()
			tc.arrange(s)
			body := map[string]interface{}{"email": "ana@example.com", "password": tc.password}
			w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "", body)

			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Equal(t, "INVALID_CREDENTIALS", jsonBody(t, w)["code"])
			assert.Empty(t, jsonBody(t, w)["token"])
			answers = append(answers, w.Body.String())
		})
	}
	for _, a := range answers[1:] {
		assert.Equal(t, answers[0], a, "the whole answer is the same in every case")
	}
}

// ---------------------------------------------------------------------------
// GetUser
// ---------------------------------------------------------------------------

func TestGetUser(t *testing.T) {
	t.Run("[ACC-08] a user reads their own account", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)

		w := performAs(t, http.MethodGet, s.handler.GetUser,
			gin.Params{{Key: "user_id", Value: u.ID.String()}}, "", nil, u.ID, participant.RoleParticipant)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		data := jsonBody(t, w)["user"].(map[string]interface{})
		assert.Equal(t, u.ID.String(), data["id"])
		assert.Equal(t, "Ana", data["name"])
		assert.Equal(t, "User", data["lastname"])
		assert.Equal(t, "ana@example.com", data["email"])
		assert.Equal(t, "participant", data["role"])
		assert.NotEmpty(t, data["created_at"])
	})

	t.Run("[ACC-08] an administrator reads any account", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)

		w := performAs(t, http.MethodGet, s.handler.GetUser,
			gin.Params{{Key: "user_id", Value: u.ID.String()}}, "", nil, uuid.New(), participant.RoleAdmin)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "ana@example.com", jsonBody(t, w)["user"].(map[string]interface{})["email"])
	})

	t.Run("[ACC-E23] a user who is not an administrator reading another account gets 403 FORBIDDEN, whether it exists or not", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)

		for _, role := range []participant.Role{participant.RoleParticipant, legacyOrganizer} {
			for _, target := range []string{u.ID.String(), uuid.NewString()} {
				w := performAs(t, http.MethodGet, s.handler.GetUser,
					gin.Params{{Key: "user_id", Value: target}}, "", nil, uuid.New(), role)
				assert.Equal(t, http.StatusForbidden, w.Code)
				assert.Equal(t, "FORBIDDEN", jsonBody(t, w)["code"])
				assert.NotContains(t, w.Body.String(), "ana@example.com")
			}
		}
	})

	t.Run("[ACC-E12] an administrator reading an account that does not exist gets 404 USER_NOT_FOUND", func(t *testing.T) {
		s := newTestUserHandlerSet()
		w := performAs(t, http.MethodGet, s.handler.GetUser,
			gin.Params{{Key: "user_id", Value: uuid.NewString()}}, "", nil, uuid.New(), participant.RoleAdmin)
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "USER_NOT_FOUND", jsonBody(t, w)["code"])
	})
}

// ---------------------------------------------------------------------------
// GetUserEvents — must only allow a user to view their own events.
// ---------------------------------------------------------------------------

func TestGetUserEvents_RejectsUnauthenticated(t *testing.T) {
	s := newTestUserHandlerSet()
	w := performRequest(t, http.MethodGet, s.handler.GetUserEvents,
		gin.Params{{Key: "user_id", Value: uuid.New().String()}}, "", nil)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "NO_AUTH_TOKEN", jsonBody(t, w)["code"])
}

func TestGetUserEvents_RejectsAccessingAnotherUsersEvents(t *testing.T) {
	s := newTestUserHandlerSet()
	authenticatedUserID := uuid.New().String()
	otherUserID := uuid.New().String()

	w := performAuthedRequest(t, http.MethodGet, s.handler.GetUserEvents,
		gin.Params{{Key: "user_id", Value: otherUserID}}, authenticatedUserID, nil)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "UNAUTHORIZED_ACCESS", jsonBody(t, w)["code"])
}

func TestGetUserEvents_Success(t *testing.T) {
	s := newTestUserHandlerSet()
	userID := uuid.New().String()
	userUUID, _ := uuid.Parse(userID)
	e := event.NewEvent("Star Party", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	s.eventRepo.byParticipant[userID] = []*event.Event{e}
	_ = userUUID

	w := performAuthedRequest(t, http.MethodGet, s.handler.GetUserEvents,
		gin.Params{{Key: "user_id", Value: userID}}, userID, nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].([]interface{})
	require.Len(t, data, 1)
	assert.Equal(t, "Star Party", data[0].(map[string]interface{})["name"])
}

// ---------------------------------------------------------------------------
// ForgotPassword — must never reveal whether an email is registered.
// ---------------------------------------------------------------------------

func TestForgotPassword_ReturnsOKForUnknownEmail(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"email": "ghost@example.com"}
	w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", body)
	s.handler.waitRecoveries()

	assert.Equal(t, http.StatusOK, w.Code, "must not leak whether the email is registered via a different status code")
}

func TestForgotPassword_GeneratesAndSavesTokenForKnownEmail(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	s.userRepo.addUser(u)

	body := map[string]interface{}{"email": "ana@example.com"}
	w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", body)
	s.handler.waitRecoveries()

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated, err := s.userRepo.GetByEmail("ana@example.com")
	require.NoError(t, err)
	assert.NotNil(t, updated.PasswordResetTokenHash, "a reset token should have been generated and saved")
	assert.True(t, updated.IsPasswordResetTokenValid())
}

func TestForgotPassword_ResponseIsIdenticalForKnownAndUnknownEmail(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	s.userRepo.addUser(u)

	knownBody := map[string]interface{}{"email": "ana@example.com"}
	wKnown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", knownBody)

	unknownBody := map[string]interface{}{"email": "ghost@example.com"}
	wUnknown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", unknownBody)
	s.handler.waitRecoveries()

	assert.Equal(t, wKnown.Code, wUnknown.Code)
	assert.Equal(t, jsonBody(t, wKnown)["message"], jsonBody(t, wUnknown)["message"],
		"the response body must be indistinguishable regardless of whether the email exists")
}

// logCapture collects the handler's log lines; safe for the goroutines that send emails.
type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (c *logCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *logCapture) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

// answersWithin runs the request and fails the test if it does not answer within 5 seconds.
func answersWithin(t *testing.T, handler gin.HandlerFunc, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- performRequest(t, http.MethodPost, handler, nil, "", body) }()
	select {
	case w := <-done:
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("the request waited for the work that depends on the account")
		return nil
	}
}

// Everything that depends on the account happens after the answer, so the request does the same
// work and takes the same whether the account exists or not (ACC-05, DEC-31); a failure there
// changes nothing the user sees and stays in the log (ACC-E28).
func TestForgotPassword_SendsTheEmailOutsideTheRequest(t *testing.T) {
	t.Run("[ACC-05] the answer does not wait for the email, which is sent afterwards", func(t *testing.T) {
		s := newVerificationSet(true)
		s.mailer.resetGate = make(chan struct{})
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))

		w := answersWithin(t, s.handler.ForgotPassword, map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		unknown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ghost@example.com"})
		assert.Equal(t, w.Body.String(), unknown.Body.String(), "the same answer whether the account exists or not")

		close(s.mailer.resetGate)
		resetURLs := s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		require.Len(t, resetURLs, 1, "the email is sent after the answer")
		updated, err := s.userRepo.GetByEmail("ana@example.com")
		require.NoError(t, err)
		assert.Equal(t, participant.HashPasswordResetToken(strings.TrimPrefix(resetURLs[0], "https://web.example/reset-password?token=")), *updated.PasswordResetTokenHash)
	})

	t.Run("[ACC-05] nothing that depends on the account happens in the request: it answers while the account lookup is held, with or without an account", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now()
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))
		lookupGate := make(chan struct{})
		s.userRepo.getByEmailFn = func(email string) (*participant.User, error) {
			<-lookupGate
			return s.userRepo.getByEmail(email)
		}

		known := answersWithin(t, s.handler.ForgotPassword, map[string]interface{}{"email": "ana@example.com"})
		unknown := answersWithin(t, s.handler.ForgotPassword, map[string]interface{}{"email": "ghost@example.com"})
		require.Equal(t, http.StatusOK, known.Code, known.Body.String())
		assert.Equal(t, known.Code, unknown.Code)
		assert.Equal(t, known.Body.String(), unknown.Body.String(), "the same answer whether the account exists or not")
		assert.Equal(t, map[string]interface{}{"message": "If that email is registered, a reset link has been sent."}, jsonBody(t, known))

		close(lookupGate)
		resetURLs := s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		require.Len(t, resetURLs, 1, "the account is looked up, its link saved and its email sent after the answer")
		updated, err := s.userRepo.getByEmail("ana@example.com")
		require.NoError(t, err)
		assert.True(t, updated.IsPasswordResetTokenValid())
	})

	t.Run("[ACC-E28] a failed send keeps the answer and the saved link; the user is not told, the log is", func(t *testing.T) {
		s := newVerificationSet(true)
		s.mailer.resetErr = errors.New("smtp down")
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		unknown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ghost@example.com"})
		assert.Equal(t, w.Body.String(), unknown.Body.String())
		assert.Empty(t, s.mailer.waitResetEmail(t), "nothing was sent")
		s.handler.waitRecoveries()
		updated, err := s.userRepo.GetByEmail("ana@example.com")
		require.NoError(t, err)
		assert.NotNil(t, updated.PasswordResetTokenHash, "the link stays saved")
		assert.NotContains(t, w.Body.String(), "smtp down", "the answer says nothing of the failure")
		assert.Contains(t, logs.String(), "failed to send password reset email", "the failure is logged (the operations guide alerts on this line)")
		assert.Contains(t, logs.String(), "smtp down")
	})

	t.Run("[ACC-E28] with emails disabled the answer is the same, nothing is sent and the log says so", func(t *testing.T) {
		s := newVerificationSet(false)
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		unknown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ghost@example.com"})
		assert.Equal(t, w.Body.String(), unknown.Body.String())
		s.handler.waitRecoveries()
		s.mailer.mu.Lock()
		defer s.mailer.mu.Unlock()
		assert.Empty(t, s.mailer.resetURLs)
		assert.Contains(t, logs.String(), "password reset email not sent: emails are disabled")
	})

	t.Run("[ACC-E28][ACC-E14] a link that cannot be saved answers the same 200, not an error; nothing is sent and the log says so", func(t *testing.T) {
		s := newVerificationSet(true)
		s.userRepo.saveResetTokenErr = errors.New("connection refused")
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		u.ID = uuid.New()
		s.userRepo.addUser(u)

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		unknown := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ghost@example.com"})
		s.handler.waitRecoveries()

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, unknown.Body.String(), w.Body.String(), "the same answer as for an email without an account")
		s.mailer.mu.Lock()
		assert.Empty(t, s.mailer.resetURLs, "a link that was not saved is not sent")
		s.mailer.mu.Unlock()
		assert.Nil(t, u.PasswordResetTokenHash)
		assert.Contains(t, logs.String(), "failed to save password reset token")
		assert.Contains(t, logs.String(), u.ID.String())
		assert.Contains(t, logs.String(), "connection refused")
		assert.NotContains(t, logs.String(), "ana@example.com")
	})

	t.Run("[ACC-E28] an account lookup that fails answers the same 200; nothing is sent and the log says so, without the email", func(t *testing.T) {
		s := newVerificationSet(true)
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))
		s.userRepo.getByEmailFn = func(string) (*participant.User, error) {
			return nil, errors.New("failed to get user by email: connection refused")
		}

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		s.handler.waitRecoveries()

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, map[string]interface{}{"message": "If that email is registered, a reset link has been sent."}, jsonBody(t, w))
		s.mailer.mu.Lock()
		assert.Empty(t, s.mailer.resetURLs)
		s.mailer.mu.Unlock()
		assert.Contains(t, logs.String(), "failed to look up the account of a password reset request")
		assert.NotContains(t, logs.String(), "ana@example.com")
	})
}

// Asking for a new link leaves the previous one without effect, also when two requests in a row
// are processed in the background in another order (ACC-05, GAR-24).
func TestForgotPassword_TheLastRequestKeepsItsLink(t *testing.T) {
	resetToken := func(s *verificationSet, link string) string {
		return strings.TrimPrefix(link, s.handler.config.Server.FrontendURL+"/reset-password?token=")
	}

	t.Run("[GAR-24][ACC-05] two requests in a row, the first one processed last: the link of the second stays, and the first one is discarded without its email", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now()
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		u.ID = uuid.New()
		s.userRepo.addUser(u)
		firstLookup := make(chan struct{})
		var mu sync.Mutex
		lookups := 0
		s.userRepo.getByEmailFn = func(email string) (*participant.User, error) {
			mu.Lock()
			lookups++
			first := lookups == 1
			mu.Unlock()
			if first {
				<-firstLookup
			}
			return s.userRepo.getByEmail(email)
		}

		first := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, first.Code, first.Body.String())
		require.Eventually(t, func() bool { mu.Lock(); defer mu.Unlock(); return lookups == 1 }, 5*time.Second, time.Millisecond,
			"the first request is being processed when the second arrives")
		s.clock = s.clock.Add(time.Second)
		second := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, second.Code, second.Body.String())
		sent := s.mailer.waitResetEmail(t)
		require.Len(t, sent, 1, "the second request saved its link and sent its email")

		close(firstLookup)
		s.handler.waitRecoveries()

		s.mailer.mu.Lock()
		assert.Equal(t, sent, s.mailer.resetURLs, "the first request, processed last, sends no email")
		s.mailer.mu.Unlock()
		require.NotNil(t, u.PasswordResetTokenHash)
		assert.Equal(t, participant.HashPasswordResetToken(resetToken(s, sent[0])), *u.PasswordResetTokenHash, "the link of the last request stays")
		assert.Contains(t, logs.String(), "password reset link discarded")

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, sent[0]), "password": "nueva-clave-456"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("[GAR-24][ACC-05] two requests in a row, the first one processed after the link of the second was used: the first is discarded without its email and no link stays", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now()
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		u.ID = uuid.New()
		s.userRepo.addUser(u)
		firstLookup := make(chan struct{})
		var mu sync.Mutex
		lookups := 0
		s.userRepo.getByEmailFn = func(email string) (*participant.User, error) {
			mu.Lock()
			lookups++
			first := lookups == 1
			mu.Unlock()
			if first {
				<-firstLookup
			}
			return s.userRepo.getByEmail(email)
		}

		performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Eventually(t, func() bool { mu.Lock(); defer mu.Unlock(); return lookups == 1 }, 5*time.Second, time.Millisecond,
			"the first request is being processed when the second arrives")
		s.clock = s.clock.Add(time.Second)
		performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		sent := s.mailer.waitResetEmail(t)
		require.Len(t, sent, 1, "the second request saved its link and sent its email")
		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, sent[0]), "password": "nueva-clave-456"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		close(firstLookup)
		s.handler.waitRecoveries()

		s.mailer.mu.Lock()
		assert.Equal(t, sent, s.mailer.resetURLs, "the first request, processed after the link was used, sends no email")
		s.mailer.mu.Unlock()
		assert.Nil(t, u.PasswordResetTokenHash, "the account keeps no recovery link")
		assert.Contains(t, logs.String(), "password reset link discarded")
	})

	t.Run("[GAR-24][ACC-E7] a link used while a later request saves its own is refused, and the link of the later request stays and works", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now()
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))
		performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		s.mailer.mu.Lock()
		earlier := s.mailer.resetURLs[0]
		s.mailer.mu.Unlock()
		// Between looking the earlier link up and consuming it, a later request saves its own.
		s.userRepo.beforeClearResetToken = func() {
			s.userRepo.beforeClearResetToken = nil
			s.clock = s.clock.Add(time.Second)
			performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
			s.mailer.waitResetEmail(t)
			s.handler.waitRecoveries()
		}

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, earlier), "password": "nueva-clave-456"})
		assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_RESET_TOKEN", jsonBody(t, w)["code"], "the earlier link was replaced before it was consumed")

		s.mailer.mu.Lock()
		sent := append([]string(nil), s.mailer.resetURLs...)
		s.mailer.mu.Unlock()
		require.Len(t, sent, 2)
		w = performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, sent[1]), "password": "otra-clave-789"})
		assert.Equal(t, http.StatusOK, w.Code, "the link of the later request still works: %s", w.Body.String())
	})

	t.Run("[ACC-05][GAR-24] two requests processed in order: the second link replaces the first, which is refused", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now()
		s.userRepo.addUser(participant.NewParticipant("Ana", "User", "ana@example.com"))

		performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		s.clock = s.clock.Add(time.Second)
		performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		sent := s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		require.Len(t, sent, 2, "each request sent its email")

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, sent[0]), "password": "nueva-clave-456"})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_RESET_TOKEN", jsonBody(t, w)["code"], "the previous link no longer works")
		w = performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": resetToken(s, sent[1]), "password": "nueva-clave-456"})
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})
}

// ---------------------------------------------------------------------------
// ResetPassword
// ---------------------------------------------------------------------------

func TestResetPassword_Success(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	require.NoError(t, u.SetPassword("oldpassword"))
	token, err := u.GeneratePasswordResetToken()
	require.NoError(t, err)
	s.userRepo.addUser(u)
	s.userRepo.resetTokenIndex[participant.HashPasswordResetToken(token)] = u

	body := map[string]interface{}{"token": token, "password": "newpassword123"}
	w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated, err := s.userRepo.GetByEmail("ana@example.com")
	require.NoError(t, err)
	assert.True(t, updated.CheckPassword("newpassword123"), "the new password must actually be persisted")
	assert.False(t, updated.CheckPassword("oldpassword"), "the old password must no longer work")
	assert.Nil(t, updated.PasswordResetTokenHash, "the reset token must be cleared after use")
}

func TestResetPassword_RejectsInvalidToken(t *testing.T) {
	s := newTestUserHandlerSet()
	body := map[string]interface{}{"token": strings.Repeat("ab", 32), "password": "newpassword123"}
	w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_RESET_TOKEN", jsonBody(t, w)["code"])
}

func TestResetPassword_RejectsMalformedToken(t *testing.T) {
	t.Run("[ACC-E1] a request without a token, or with one that is not 64 hexadecimal characters, answers 400 INVALID_PAYLOAD before looking it up", func(t *testing.T) {
		for name, body := range map[string]map[string]interface{}{
			"missing":        {"password": "newpassword123"},
			"63 chars":       {"token": strings.Repeat("a", 63), "password": "newpassword123"},
			"65 chars":       {"token": strings.Repeat("a", 65), "password": "newpassword123"},
			"a megabyte":     {"token": strings.Repeat("a", 1_000_000), "password": "newpassword123"},
			"not hex":        {"token": strings.Repeat("z", 64), "password": "newpassword123"},
			"0x prefix":      {"token": "0x" + strings.Repeat("a", 62), "password": "newpassword123"},
			"0X prefix":      {"token": "0X" + strings.Repeat("a", 62), "password": "newpassword123"},
			"not a link one": {"token": "does-not-exist", "password": "newpassword123"},
		} {
			s := newTestUserHandlerSet()
			w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", body)

			assert.Equal(t, http.StatusBadRequest, w.Code, name)
			got := jsonBody(t, w)
			assert.Equal(t, "INVALID_PAYLOAD", got["code"], name)
			assert.Contains(t, got["details"], "Token", "%s: the detail names the field, as for a missing token", name)
			assert.Zero(t, s.userRepo.resetTokenLookups, "%s: a malformed token is never looked up", name)
		}
	})
}

func TestResetPassword_RejectsExpiredToken(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	token, err := u.GeneratePasswordResetToken()
	require.NoError(t, err)
	expired := time.Now().Add(-1 * time.Hour)
	u.PasswordResetExpiresAt = &expired
	s.userRepo.addUser(u)
	s.userRepo.resetTokenIndex[participant.HashPasswordResetToken(token)] = u

	body := map[string]interface{}{"token": token, "password": "newpassword123"}
	w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "EXPIRED_RESET_TOKEN", jsonBody(t, w)["code"])
}

func TestResetPassword_RejectsShortNewPassword(t *testing.T) {
	s := newTestUserHandlerSet()
	u := participant.NewParticipant("Ana", "User", "ana@example.com")
	token, err := u.GeneratePasswordResetToken()
	require.NoError(t, err)
	s.userRepo.addUser(u)
	s.userRepo.resetTokenIndex[participant.HashPasswordResetToken(token)] = u

	body := map[string]interface{}{"token": token, "password": "short"}
	w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// The reset token is stored hashed (#651)
// ---------------------------------------------------------------------------

func TestPasswordResetTokenStoredAsHash(t *testing.T) {
	t.Run("[GAR-22] asking for a reset link saves only the hash of the token the email carries", func(t *testing.T) {
		s := newVerificationSet(true)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)

		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		resetURLs := s.mailer.waitResetEmail(t)
		s.handler.waitRecoveries()
		require.Len(t, resetURLs, 1, "the reset email was sent")
		linkToken := strings.TrimPrefix(resetURLs[0], s.handler.config.Server.FrontendURL+"/reset-password?token=")
		require.Len(t, linkToken, 64)
		updated, err := s.userRepo.GetByEmail("ana@example.com")
		require.NoError(t, err)
		require.NotNil(t, updated.PasswordResetTokenHash)
		assert.NotEqual(t, linkToken, *updated.PasswordResetTokenHash, "the token of the link is never stored")
		assert.Equal(t, participant.HashPasswordResetToken(linkToken), *updated.PasswordResetTokenHash)
		_, found := s.userRepo.resetTokenIndex[linkToken]
		assert.False(t, found, "the stored value cannot be used as the link")
	})

	t.Run("[651-AC-02][ACC-06] the token of the link sets the new password, looked up by its hash", func(t *testing.T) {
		s := newVerificationSet(true)
		s.clock = time.Now() // the link expires an hour after the request, and is checked against the wall clock
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)
		w := performRequest(t, http.MethodPost, s.handler.ForgotPassword, nil, "", map[string]interface{}{"email": "ana@example.com"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		linkToken := strings.TrimPrefix(s.mailer.waitResetEmail(t)[0], s.handler.config.Server.FrontendURL+"/reset-password?token=")
		s.handler.waitRecoveries()

		w = performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": linkToken, "password": "nueva-clave-456"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.True(t, u.CheckPassword("nueva-clave-456"))
		assert.Nil(t, u.PasswordResetTokenHash, "the link is consumed")
	})

	t.Run("[651-AC-02][ACC-E7] the stored hash does not work as the token of the link, and a used link is refused", func(t *testing.T) {
		s := newVerificationSet(true)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)
		linkToken, hash, expiresAt, err := participant.NewPasswordResetToken(time.Now())
		require.NoError(t, err)
		saved, err := s.userRepo.SavePasswordResetToken(u.ID, hash, expiresAt.Add(-participant.PasswordResetTTL), expiresAt)
		require.NoError(t, err)
		require.True(t, saved)

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": *u.PasswordResetTokenHash, "password": "nueva-clave-456"})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_RESET_TOKEN", jsonBody(t, w)["code"], "what the database holds is not a usable link")

		w = performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": linkToken, "password": "nueva-clave-456"})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		w = performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": linkToken, "password": "otra-clave-789"})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_RESET_TOKEN", jsonBody(t, w)["code"], "a link serves once")
	})

	t.Run("[651-AC-02][ACC-E8] an expired link is refused", func(t *testing.T) {
		s := newVerificationSet(true)
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		s.userRepo.addUser(u)
		// Requested an hour and a minute ago: it expired a minute ago.
		linkToken, hash, expiresAt, err := participant.NewPasswordResetToken(time.Now().Add(-time.Hour - time.Minute))
		require.NoError(t, err)
		saved, err := s.userRepo.SavePasswordResetToken(u.ID, hash, expiresAt.Add(-participant.PasswordResetTTL), expiresAt)
		require.NoError(t, err)
		require.True(t, saved)

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "", map[string]interface{}{"token": linkToken, "password": "nueva-clave-456"})
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "EXPIRED_RESET_TOKEN", jsonBody(t, w)["code"])
	})
}
