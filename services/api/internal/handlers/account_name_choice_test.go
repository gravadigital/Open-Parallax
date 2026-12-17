package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// squattedAccount is an account someone registered with an email that is not theirs: a password,
// a name they chose and the email never verified.
func squattedAccount(t *testing.T, email string) *participant.User {
	t.Helper()
	u := participant.NewParticipant("Ocupante", "", email)
	u.ID = uuid.New()
	require.NoError(t, u.SetPassword("squatter-password"))
	return u
}

func TestResolveUser_NameToChooseAfterTheLink(t *testing.T) {
	t.Run("[ACC-16][GAR-18] linking an account whose email was not verified leaves its name to choose", func(t *testing.T) {
		userRepo := newMockUserRepository()
		userRepo.addUser(squattedAccount(t, "owner@example.com"))

		res, err := resolveUser(&GoogleProfile{GoogleID: "g-owner", Email: "owner@example.com", Name: "Owner"}, userRepo)
		require.NoError(t, err)
		assert.True(t, res.NameRequired())
		assert.True(t, res.PasswordRemoved)
	})

	t.Run("[ACC-16] linking an account whose email was already verified keeps its name", func(t *testing.T) {
		userRepo := newMockUserRepository()
		u := participant.NewParticipant("Dueña", "", "verified@example.com")
		u.ID = uuid.New()
		verifiedAt := time.Now().Add(-time.Hour)
		u.EmailVerifiedAt = &verifiedAt
		userRepo.addUser(u)

		res, err := resolveUser(&GoogleProfile{GoogleID: "g-verified", Email: "verified@example.com", Name: "Google Name"}, userRepo)
		require.NoError(t, err)
		assert.False(t, res.NameRequired())
		assert.Equal(t, "Dueña", res.User.Name)
	})

	t.Run("[ACC-16] an account linked earlier that has not chosen its name still has to", func(t *testing.T) {
		userRepo := newMockUserRepository()
		googleID := "g-back"
		u := &participant.User{ID: uuid.New(), Name: "Ocupante", Email: "back@example.com", GoogleID: &googleID, NamePending: true}
		userRepo.addUser(u)

		res, err := resolveUser(&GoogleProfile{GoogleID: googleID, Email: "back@example.com", Name: "Owner"}, userRepo)
		require.NoError(t, err)
		assert.Equal(t, "existing_user", res.Status)
		assert.True(t, res.NameRequired())
	})
}

func TestResolveUser_NoticeAfterTheNameOnALaterSignIn(t *testing.T) {
	t.Run("[ACC-12][ACC-16] a later Google sign-in that still has the name to choose still reports the removed password", func(t *testing.T) {
		userRepo := newMockUserRepository()
		userRepo.addUser(squattedAccount(t, "owner@example.com"))
		profile := &GoogleProfile{GoogleID: "g-owner", Email: "owner@example.com", Name: "Owner"}
		_, err := resolveUser(profile, userRepo) // the link; the owner leaves the name step

		require.NoError(t, err)
		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.True(t, res.NameRequired())
		assert.True(t, res.PasswordRemoved, "the notice goes after the name, also on a later entry")
	})

	t.Run("[ACC-12] once the owner defined a password with the recovery link, there is no notice", func(t *testing.T) {
		userRepo := newMockUserRepository()
		owner := squattedAccount(t, "owner@example.com")
		userRepo.addUser(owner)
		profile := &GoogleProfile{GoogleID: "g-owner", Email: "owner@example.com", Name: "Owner"}
		_, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		require.NoError(t, owner.SetPassword("owner-password"))

		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.True(t, res.NameRequired())
		assert.False(t, res.PasswordRemoved)
	})

	t.Run("[ACC-12] once the name is chosen, a later sign-in reports nothing", func(t *testing.T) {
		userRepo := newMockUserRepository()
		owner := squattedAccount(t, "owner@example.com")
		userRepo.addUser(owner)
		profile := &GoogleProfile{GoogleID: "g-owner", Email: "owner@example.com", Name: "Owner"}
		_, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		require.NoError(t, userRepo.ChoosePendingName(owner.ID, "Dueña"))

		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.False(t, res.NameRequired())
		assert.False(t, res.PasswordRemoved)
	})
}

func TestVerifyGoogleToken_SaysTheNameIsToChoose(t *testing.T) {
	t.Run("[ACC-16][ACC-12] the answer says the name is to choose and proposes the Google name, never the previous one", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		s.userRepo.addUser(squattedAccount(t, "owner@example.com"))
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-owner", Email: "owner@example.com", Name: "Owner From Google"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "valid-token"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "existing_user", resp["status"])
		assert.NotEmpty(t, resp["token"], "the session is issued: the name is chosen with it")
		assert.Equal(t, true, resp["password_removed"])
		user := resp["user"].(map[string]interface{})
		assert.Equal(t, true, user["name_required"])
		profile, ok := resp["profile"].(map[string]interface{})
		require.True(t, ok, "the profile carries the name to propose")
		assert.Equal(t, "Owner From Google", profile["suggested_name"])
	})

	t.Run("[ACC-16] an account whose email was verified enters with its name and nothing to choose", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		u := participant.NewParticipant("Dueña", "", "verified@example.com")
		u.ID = uuid.New()
		verifiedAt := time.Now()
		u.EmailVerifiedAt = &verifiedAt
		s.userRepo.addUser(u)
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-verified", Email: "verified@example.com", Name: "Google Name"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "valid-token"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		user := resp["user"].(map[string]interface{})
		assert.Equal(t, false, user["name_required"])
		assert.Equal(t, "Dueña", user["username"])
		assert.Nil(t, resp["profile"])
	})
}

func TestAuthenticateUser_SaysTheNameIsToChoose(t *testing.T) {
	t.Run("[ACC-16] signing in with a password defined after the link still asks for the name", func(t *testing.T) {
		s := newTestUserHandlerSet()
		googleID := "g-owner"
		u := participant.NewParticipant("Ocupante", "", "owner@example.com")
		u.GoogleID = &googleID
		u.NamePending = true
		require.NoError(t, u.SetPassword("owner-password"))
		s.userRepo.addUser(u)

		w := performRequest(t, http.MethodPost, s.handler.AuthenticateUser, nil, "", map[string]interface{}{"email": "owner@example.com", "password": "owner-password"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, true, jsonBody(t, w)["user"].(map[string]interface{})["name_required"])
	})
}

func TestChooseName(t *testing.T) {
	pendingAccount := func(s *testUserHandlerSet) *participant.User {
		googleID := "g-" + uuid.NewString()
		u := &participant.User{ID: uuid.New(), Name: "Ocupante", Email: uuid.NewString() + "@example.com", GoogleID: &googleID, NamePending: true, Role: participant.RoleParticipant}
		s.userRepo.addUser(u)
		return u
	}

	t.Run("[ACC-16] the account of the session chooses its name and has nothing left to choose", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Dueña Real"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		user := jsonBody(t, w)["user"].(map[string]interface{})
		assert.Equal(t, "Dueña Real", user["name"])
		assert.Equal(t, false, user["name_required"])
		assert.Equal(t, "Dueña Real", u.Name)
		assert.False(t, u.NamePending)
	})

	t.Run("[ACC-16][ACC-11] the owner may keep the name the account had: it is not another account's", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Ocupante"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.False(t, u.NamePending)
	})

	t.Run("[ACC-E11][ACC-11] a name another account uses is refused and the name stays to choose", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)
		s.userRepo.addUser(&participant.User{ID: uuid.New(), Name: "Tomado", Email: "other@example.com"})

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Tomado"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "USERNAME_ALREADY_EXISTS", jsonBody(t, w)["code"])
		assert.Equal(t, "Ocupante", u.Name)
		assert.True(t, u.NamePending)
	})

	t.Run("[ACC-E30] an account with no name to choose keeps its name", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := participant.NewParticipant("Ana", "", "ana@example.com")
		s.userRepo.addUser(u)

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Otra"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "NAME_NOT_PENDING", jsonBody(t, w)["code"])
		assert.Equal(t, "Ana", u.Name)
	})

	t.Run("[ACC-E1] a name out of its bounds is refused with the detail", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)

		for _, name := range []string{"", "A", "with\ttab"} {
			w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": name})
			require.Equal(t, http.StatusBadRequest, w.Code, name)
			assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
		}
		assert.True(t, u.NamePending)
	})

	t.Run("[ACC-E1][ACC-16] the spaces at the ends are removed, and a name of only spaces is missing", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)

		for _, name := range []string{"  ", " A "} {
			w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": name})
			require.Equal(t, http.StatusBadRequest, w.Code, "%q", name)
			assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
		}
		assert.True(t, u.NamePending)

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "  Dueña Real  "})
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "Dueña Real", u.Name)
	})

	t.Run("[ACC-11][ACC-E11] a name another account uses, with spaces at the ends, is the same name", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)
		s.userRepo.addUser(&participant.User{ID: uuid.New(), Name: "Tomado", Email: "other@example.com"})

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Tomado "})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "USERNAME_ALREADY_EXISTS", jsonBody(t, w)["code"])
		assert.True(t, u.NamePending)
	})

	t.Run("[ACC-E14][NFR-04] an internal failure saving the chosen name answers a fixed message", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := pendingAccount(s)
		s.userRepo.choosePendingNameErr = errors.New("pq: connection reset by peer")

		w := performAuthedRequest(t, http.MethodPost, s.handler.ChooseName, nil, u.ID.String(), map[string]interface{}{"username": "Dueña"})

		require.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "DB_ERROR", jsonBody(t, w)["code"])
		assert.NotContains(t, w.Body.String(), "connection reset")
	})
}

func TestRegisterGoogleUser_TrimsTheName(t *testing.T) {
	newSet := func() *testGoogleAuthHandlerSet {
		s := newTestGoogleAuthHandlerSet()
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-" + uuid.NewString(), Email: uuid.NewString() + "@example.com", Name: "Google"}, nil
		}
		return s
	}

	t.Run("[ACC-E1][ACC-03] a name of only spaces is missing", func(t *testing.T) {
		s := newSet()
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", map[string]interface{}{"token": "t", "username": "   "})
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
	})

	t.Run("[ACC-03][ACC-11] the account is created with the name without the spaces at the ends", func(t *testing.T) {
		s := newSet()
		var checked string
		s.userRepo.usernameExistsFn = func(name string) (bool, error) { checked = name; return false, nil }
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", map[string]interface{}{"token": "t", "username": "  Leo Gómez "})
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Equal(t, "Leo Gómez", jsonBody(t, w)["user"].(map[string]interface{})["username"])
		assert.Equal(t, "Leo Gómez", checked, "uniqueness compares the trimmed name")
	})
}
