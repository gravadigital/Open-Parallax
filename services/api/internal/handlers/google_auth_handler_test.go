package handlers

import (
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testGoogleAuthHandlerSet bundles the mock dependencies a GoogleAuthHandler needs.
type testGoogleAuthHandlerSet struct {
	userRepo *mockUserRepository
	handler  *GoogleAuthHandler
}

func newTestGoogleAuthHandlerSet() *testGoogleAuthHandlerSet {
	s := &testGoogleAuthHandlerSet{userRepo: newMockUserRepository()}
	s.handler = NewGoogleAuthHandler(s.userRepo, &config.Config{})
	return s
}

// ---------------------------------------------------------------------------
// resolveUser — the actual business logic, testable in isolation since it
// takes the repository as a parameter rather than reaching for the network.
// ---------------------------------------------------------------------------

func TestResolveUser_NewUserWhenNeitherGoogleIDNorEmailMatch(t *testing.T) {
	userRepo := newMockUserRepository()
	profile := &GoogleProfile{GoogleID: "g-123", Email: "new@example.com", Name: "New Person"}

	res, err := resolveUser(profile, userRepo)
	require.NoError(t, err)
	assert.Equal(t, "new_user", res.Status)
	assert.Nil(t, res.User)
}

func TestResolveUser_ExistingUserFoundByGoogleID(t *testing.T) {
	userRepo := newMockUserRepository()
	googleID := "g-123"
	existing := &participant.User{Name: "Existing", Email: "existing@example.com", GoogleID: &googleID}
	userRepo.addUser(existing)

	profile := &GoogleProfile{GoogleID: googleID, Email: "existing@example.com", Name: "Existing"}
	res, err := resolveUser(profile, userRepo)
	require.NoError(t, err)
	assert.Equal(t, "existing_user", res.Status)
	assert.Equal(t, existing.Email, res.User.Email)
}

func TestResolveUser_LinksGoogleIDToExistingEmailAccount(t *testing.T) {
	t.Run("[ACC-04] linking an account with a password by its email links the identity and removes the password", func(t *testing.T) {
		userRepo := newMockUserRepository()
		// A password-based account with the same email, but no google_id linked yet.
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com")
		require.NoError(t, existing.SetPassword("attacker-password"))
		userRepo.addUser(existing)
		require.Nil(t, existing.GoogleID)

		profile := &GoogleProfile{GoogleID: "g-456", Email: "existing@example.com", Name: "Existing"}
		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.Equal(t, "existing_user", res.Status)
		assert.True(t, res.PasswordRemoved)

		updated, err := userRepo.GetByEmail("existing@example.com")
		require.NoError(t, err)
		require.NotNil(t, updated.GoogleID, "the google_id should have been linked to the existing account")
		assert.Equal(t, "g-456", *updated.GoogleID)
		assert.Nil(t, updated.PasswordHash, "whoever defined the password no longer signs in with it")
		assert.False(t, updated.CheckPassword("attacker-password"))
	})

	t.Run("[ACC-04] linking an account without a password removes nothing", func(t *testing.T) {
		userRepo := newMockUserRepository()
		existing := participant.NewParticipant("Signed", "Up", "signed-up@example.com")
		userRepo.addUser(existing)

		profile := &GoogleProfile{GoogleID: "g-789", Email: "signed-up@example.com", Name: "Signed"}
		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.Equal(t, "existing_user", res.Status)
		assert.False(t, res.PasswordRemoved)
		require.NotNil(t, res.User.GoogleID)
		assert.Equal(t, "g-789", *res.User.GoogleID)
	})
}

func TestResolveUser_RefusesAnotherGoogleIdentityForTheSameEmail(t *testing.T) {
	t.Run("[ACC-E16] an account whose email already has another Google identity is not entered and does not change", func(t *testing.T) {
		userRepo := newMockUserRepository()
		originalGoogleID := "g-original"
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com")
		existing.GoogleID = &originalGoogleID
		require.NoError(t, existing.SetPassword("owner-password"))
		userRepo.addUser(existing)

		profile := &GoogleProfile{GoogleID: "g-recycled", Email: "existing@example.com", Name: "Someone"}
		res, err := resolveUser(profile, userRepo)
		assert.ErrorIs(t, err, ErrGoogleIdentityMismatch)
		assert.Nil(t, res)

		unchanged, err := userRepo.GetByEmail("existing@example.com")
		require.NoError(t, err)
		assert.Equal(t, originalGoogleID, *unchanged.GoogleID)
		assert.True(t, unchanged.CheckPassword("owner-password"))
	})
}

func TestResolveUser_SameIdentityLinkedByAConcurrentSignIn(t *testing.T) {
	t.Run("[GAR-18][ACC-04] when a simultaneous sign-in of the same identity linked the account first, it enters", func(t *testing.T) {
		userRepo := newMockUserRepository()
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com")
		userRepo.addUser(existing)
		// The conditional write finds the identity already stored by the other request.
		userRepo.linkGoogleIdentityFn = func(u *participant.User, googleID string) (postgres.GoogleLink, error) {
			u.GoogleID = &googleID
			return postgres.GoogleLink{}, postgres.ErrGoogleIdentityAlreadyLinked
		}

		profile := &GoogleProfile{GoogleID: "g-same", Email: "existing@example.com", Name: "Existing"}
		res, err := resolveUser(profile, userRepo)
		require.NoError(t, err)
		assert.Equal(t, "existing_user", res.Status)
		assert.False(t, res.PasswordRemoved)
	})

	t.Run("[GAR-18][ACC-E16] when a simultaneous sign-in of another identity linked the account first, it is refused", func(t *testing.T) {
		userRepo := newMockUserRepository()
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com")
		userRepo.addUser(existing)
		userRepo.linkGoogleIdentityFn = func(u *participant.User, googleID string) (postgres.GoogleLink, error) {
			other := "g-other"
			u.GoogleID = &other
			return postgres.GoogleLink{}, postgres.ErrGoogleIdentityAlreadyLinked
		}

		profile := &GoogleProfile{GoogleID: "g-late", Email: "existing@example.com", Name: "Existing"}
		_, err := resolveUser(profile, userRepo)
		assert.ErrorIs(t, err, ErrGoogleIdentityMismatch)
	})
}

// ---------------------------------------------------------------------------
// VerifyGoogleToken
// ---------------------------------------------------------------------------

func TestVerifyGoogleToken_RejectsInvalidToken(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return nil, ErrInvalidGoogleToken
	}

	body := map[string]interface{}{"token": "bad-token"}
	w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", body)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "INVALID_GOOGLE_TOKEN", jsonBody(t, w)["code"])
}

func TestVerifyGoogleToken_ReportsGoogleAPIUnavailable(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return nil, errors.New("network is unreachable")
	}

	body := map[string]interface{}{"token": "any-token"}
	w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", body)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "GOOGLE_API_ERROR", jsonBody(t, w)["code"])
}

func TestVerifyGoogleToken_ReturnsNewUserStatusForUnknownProfile(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return &GoogleProfile{GoogleID: "g-1", Email: "fresh@example.com", Name: "Fresh Person"}, nil
	}

	body := map[string]interface{}{"token": "valid-token"}
	w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "new_user", resp["status"])
	assert.Empty(t, resp["token"], "a new user must not receive a JWT before completing registration")
}

func TestVerifyGoogleToken_ReturnsJWTForExistingUser(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	googleID := "g-1"
	// A real persisted user always has a non-nil ID (assigned by GORM on
	// creation); VerifyGoogleToken never calls Create for an existing user,
	// so the JWT it mints must come from the ID already on the loaded row.
	existing := &participant.User{ID: uuid.New(), Name: "Existing", Email: "existing@example.com", GoogleID: &googleID, Role: participant.RoleParticipant}
	s.userRepo.addUser(existing)

	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return &GoogleProfile{GoogleID: googleID, Email: "existing@example.com", Name: "Existing"}, nil
	}

	body := map[string]interface{}{"token": "valid-token"}
	w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "existing_user", resp["status"])
	token := resp["token"].(string)
	require.NotEmpty(t, token)

	claims, err := auth.ValidateToken(token)
	require.NoError(t, err)
	assert.Equal(t, "existing@example.com", claims.Email)
	assert.Equal(t, existing.ID.String(), claims.UserID)
}

func TestVerifyGoogleToken_ReportsRemovedPassword(t *testing.T) {
	t.Run("[ACC-04][ACC-12] the existing-user answer says the link removed the password", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com")
		existing.ID = uuid.New()
		require.NoError(t, existing.SetPassword("attacker-password"))
		s.userRepo.addUser(existing)
		s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-owner", Email: "existing@example.com", Name: "Owner"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "valid-token"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "existing_user", resp["status"])
		assert.Equal(t, true, resp["password_removed"])
		assert.NotEmpty(t, resp["token"])
	})

	t.Run("[ACC-12] signing in with the identity already linked does not report a removed password", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		googleID := "g-1"
		existing := &participant.User{ID: uuid.New(), Name: "Existing", Email: "existing@example.com", GoogleID: &googleID, Role: participant.RoleParticipant}
		s.userRepo.addUser(existing)
		s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: googleID, Email: "existing@example.com", Name: "Existing"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "valid-token"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, false, jsonBody(t, w)["password_removed"])
	})
}

func TestVerifyGoogleToken_RefusesAnotherGoogleIdentity(t *testing.T) {
	t.Run("[ACC-E16] the account of the email has another Google identity: 409 GOOGLE_IDENTITY_MISMATCH without a session", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		original := "g-original"
		existing := &participant.User{ID: uuid.New(), Name: "Existing", Email: "existing@example.com", GoogleID: &original, Role: participant.RoleParticipant}
		s.userRepo.addUser(existing)
		s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-recycled", Email: "existing@example.com", Name: "Someone"}, nil
		}

		w := performRequest(t, http.MethodPost, s.handler.VerifyGoogleToken, nil, "", map[string]interface{}{"token": "valid-token"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "GOOGLE_IDENTITY_MISMATCH", resp["code"])
		assert.Nil(t, resp["token"])
		assert.Equal(t, original, *existing.GoogleID)
	})
}

// ---------------------------------------------------------------------------
// RegisterGoogleUser
// ---------------------------------------------------------------------------

func TestRegisterGoogleUser_Success(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return &GoogleProfile{GoogleID: "g-1", Email: "new@example.com", Name: "New Person"}, nil
	}

	body := map[string]interface{}{"token": "valid-token", "username": "newperson"}
	w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	created, err := s.userRepo.GetByEmail("new@example.com")
	require.NoError(t, err)
	assert.Equal(t, "newperson", created.Name)
	require.NotNil(t, created.GoogleID)
	assert.Equal(t, "g-1", *created.GoogleID)
	assert.Nil(t, created.PasswordHash, "an OAuth-created user must have no password")
}

func TestRegisterGoogleUser_RejectsInvalidToken(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return nil, ErrInvalidGoogleToken
	}

	body := map[string]interface{}{"token": "bad-token", "username": "newperson"}
	w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "INVALID_GOOGLE_TOKEN", jsonBody(t, w)["code"])
}

func TestRegisterGoogleUser_RejectsDuplicateUsername(t *testing.T) {
	s := newTestGoogleAuthHandlerSet()
	s.userRepo.usernameExistsFn = func(username string) (bool, error) {
		return username == "taken", nil
	}
	s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
		return &GoogleProfile{GoogleID: "g-1", Email: "new@example.com", Name: "New Person"}, nil
	}

	body := map[string]interface{}{"token": "valid-token", "username": "taken"}
	w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "USERNAME_ALREADY_EXISTS", jsonBody(t, w)["code"])
}

func TestRegisterGoogleUser_RefusesANameTakenWhileRegistering(t *testing.T) {
	t.Run("[ACC-E11] a name saved by another Google registration after the check answers 409 USERNAME_ALREADY_EXISTS", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		s.userRepo.createErr = postgres.ErrUsernameAlreadyExists
		s.handler.verifyToken = func(accessToken string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-1", Email: "new@example.com", Name: "New Person"}, nil
		}

		body := map[string]interface{}{"token": "valid-token", "username": "taken"}
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)

		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Equal(t, "USERNAME_ALREADY_EXISTS", jsonBody(t, w)["code"])
	})
}

func TestRegisterGoogleUser_RefusesAnExistingAccount(t *testing.T) {
	register := func(t *testing.T, s *testGoogleAuthHandlerSet, profile GoogleProfile) map[string]interface{} {
		t.Helper()
		s.handler.verifyToken = func(string) (*GoogleProfile, error) { return &profile, nil }
		body := map[string]interface{}{"token": "valid-token", "username": "Nueva Persona"}
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		out := jsonBody(t, w)
		assert.Nil(t, out["token"], "no session is issued")
		return out
	}

	t.Run("[ACC-E15] the email already has an account with a password: 409 EMAIL_ALREADY_EXISTS, as the password register, and nothing is created", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		owner := participant.NewParticipant("Owner", "", "taken@example.com")
		require.NoError(t, owner.SetPassword("password-123"))
		s.userRepo.addUser(owner)

		out := register(t, s, GoogleProfile{GoogleID: "g-new", Email: "taken@example.com", Name: "Someone"})
		assert.Equal(t, "EMAIL_ALREADY_EXISTS", out["code"])
		assert.Len(t, s.userRepo.users, 1)
		assert.Nil(t, owner.GoogleID, "the existing account is not linked by the register")
	})

	t.Run("[ACC-E15] the email and the identity both have an account: the email goes first", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		googleID := "g-1"
		s.userRepo.addUser(&participant.User{ID: uuid.New(), Name: "Owner", Email: "taken@example.com", GoogleID: &googleID})

		out := register(t, s, GoogleProfile{GoogleID: googleID, Email: "taken@example.com", Name: "Someone"})
		assert.Equal(t, "EMAIL_ALREADY_EXISTS", out["code"])
	})

	t.Run("[ACC-E29] the email has no account but the Google identity has one with another email: 409 GOOGLE_IDENTITY_ALREADY_EXISTS, and nothing is created", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		googleID := "g-1"
		s.userRepo.addUser(&participant.User{ID: uuid.New(), Name: "Owner", Email: "old@example.com", GoogleID: &googleID})

		out := register(t, s, GoogleProfile{GoogleID: googleID, Email: "new@example.com", Name: "Someone"})
		assert.Equal(t, "GOOGLE_IDENTITY_ALREADY_EXISTS", out["code"])
		assert.Len(t, s.userRepo.users, 1)
		_, err := s.userRepo.GetByEmail("new@example.com")
		assert.Error(t, err)
	})
}

func TestRegisterGoogleUser_InternalFailureOnCreate(t *testing.T) {
	t.Run("[ACC-E14] a failure saving the account answers 500 INTERNAL_ERROR without the error's text", func(t *testing.T) {
		s := newTestGoogleAuthHandlerSet()
		s.userRepo.createErr = errors.New("connection refused to 10.0.0.5")
		s.handler.verifyToken = func(string) (*GoogleProfile, error) {
			return &GoogleProfile{GoogleID: "g-1", Email: "new@example.com", Name: "New"}, nil
		}
		body := map[string]interface{}{"token": "valid-token", "username": "Nueva Persona"}
		w := performRequest(t, http.MethodPost, s.handler.RegisterGoogleUser, nil, "", body)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "INTERNAL_ERROR", jsonBody(t, w)["code"])
		assert.NotContains(t, w.Body.String(), "10.0.0.5")
	})
}
