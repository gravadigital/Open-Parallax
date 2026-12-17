package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// GoogleAuthHandler handles Google OAuth authentication endpoints.
type GoogleAuthHandler struct {
	userRepo postgres.UserRepository
	cfg      *config.Config
	log      *log.Logger

	// verifyToken validates a Google access token and returns the caller's
	// profile. Defaults to the real network call (googleAccessTokenVerifier);
	// swappable in tests to avoid hitting Google's API.
	verifyToken func(accessToken string) (*GoogleProfile, error)
}

// NewGoogleAuthHandler creates a new GoogleAuthHandler.
func NewGoogleAuthHandler(userRepo postgres.UserRepository, cfg *config.Config) *GoogleAuthHandler {
	verifier := newGoogleAccessTokenVerifier(cfg.Google.ClientID)
	if cfg.Google.TokenInfoURL != "" {
		verifier.tokenInfoURL = cfg.Google.TokenInfoURL
	}
	if cfg.Google.UserInfoURL != "" {
		verifier.userInfoURL = cfg.Google.UserInfoURL
	}
	return &GoogleAuthHandler{
		userRepo:    userRepo,
		cfg:         cfg,
		log:         logger.Handler("google_auth"),
		verifyToken: verifier.verify,
	}
}

// VerifyGoogleTokenRequest is the request body for POST /auth/google/verify.
type VerifyGoogleTokenRequest struct {
	Token string `json:"token" binding:"required"`
}

// RegisterGoogleUserRequest is the request body for POST /auth/google/register.
type RegisterGoogleUserRequest struct {
	Token    string `json:"token" binding:"required"`
	Username string `json:"username" binding:"required,min=2,max=100,excludesall=\t\n\r"`
}

// VerifyGoogleToken handles POST /api/v1/auth/google/verify.
// It validates the Google access token and determines if the user is new or existing.
func (h *GoogleAuthHandler) VerifyGoogleToken(c *gin.Context) {
	h.log.Debug("received google token verification request")

	var req VerifyGoogleTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	profile, err := h.verifyToken(req.Token)
	if err != nil {
		if errors.Is(err, ErrInvalidGoogleToken) {
			h.log.Warn("invalid google token received", "error", err)
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired Google token",
				"code":  "INVALID_GOOGLE_TOKEN",
			})
			return
		}
		h.log.Error("google API error during token verification", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to contact Google API",
			"code":  "GOOGLE_API_ERROR",
		})
		return
	}

	resolution, err := resolveUser(profile, h.userRepo)
	if errors.Is(err, ErrGoogleIdentityMismatch) {
		h.log.Warn("google sign-in refused: the account of the email has another google identity")
		c.JSON(http.StatusConflict, gin.H{
			"error": "The account of this email is linked to another Google account",
			"code":  "GOOGLE_IDENTITY_MISMATCH",
		})
		return
	}
	if err != nil {
		h.log.Error("failed to resolve user", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to resolve user",
			"code":  "INTERNAL_ERROR",
		})
		return
	}

	if resolution.Status == "existing_user" {
		token, err := auth.GenerateToken(resolution.User.ID, resolution.User.Email, resolution.User.Role)
		if err != nil {
			h.log.Error("failed to generate JWT", "error", err, "user_id", resolution.User.ID)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to generate token",
				"code":  "INTERNAL_ERROR",
			})
			return
		}

		h.log.Info("existing google user authenticated", "user_id", resolution.User.ID, "name_required", resolution.NameRequired())
		body := gin.H{
			"status":           "existing_user",
			"token":            token,
			"password_removed": resolution.PasswordRemoved,
			"user": gin.H{
				"id":             resolution.User.ID,
				"email":          resolution.User.Email,
				"username":       resolution.User.Name,
				"email_verified": resolution.User.IsEmailVerified(),
				"name_required":  resolution.NameRequired(),
			},
		}
		// ACC-16: the owner chooses the name before entering; the web proposes the Google one.
		if resolution.NameRequired() {
			body["profile"] = gin.H{
				"email":          profile.Email,
				"suggested_name": profile.Name,
			}
		}
		c.JSON(http.StatusOK, body)
		return
	}

	h.log.Info("new google user detected")
	c.JSON(http.StatusOK, gin.H{
		"status":       "new_user",
		"google_token": req.Token,
		"profile": gin.H{
			"email":          profile.Email,
			"suggested_name": profile.Name,
		},
	})
}

// RegisterGoogleUser handles POST /api/v1/auth/google/register.
// It creates a new user account for a Google-authenticated user with a chosen username.
func (h *GoogleAuthHandler) RegisterGoogleUser(c *gin.Context) {
	h.log.Debug("received google user registration request")

	var req RegisterGoogleUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	username, ok := trimmedAccountName(c, req.Username)
	if !ok {
		return
	}

	// Re-validate the Google token to prevent account creation with intercepted tokens
	profile, err := h.verifyToken(req.Token)
	if err != nil {
		if errors.Is(err, ErrInvalidGoogleToken) {
			h.log.Warn("invalid google token in registration", "error", err)
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired Google token",
				"code":  "INVALID_GOOGLE_TOKEN",
			})
			return
		}
		h.log.Error("google API error during registration", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to contact Google API",
			"code":  "GOOGLE_API_ERROR",
		})
		return
	}

	// Check username uniqueness
	usernameExists, err := h.userRepo.UsernameExists(username)
	if err != nil {
		h.log.Error("failed to check username existence", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to validate username",
			"code":  "INTERNAL_ERROR",
		})
		return
	}
	if usernameExists {
		h.log.Warn("username already in use")
		c.JSON(http.StatusConflict, gin.H{
			"error": "Username is already in use",
			"code":  "USERNAME_ALREADY_EXISTS",
		})
		return
	}

	// Create the new user with no password (OAuth user); Google proved the email (ACC-15).
	googleID := profile.GoogleID
	verifiedAt := time.Now()
	newUser := &participant.User{
		Name:            username,
		Email:           profile.Email,
		GoogleID:        &googleID,
		Role:            participant.RoleParticipant,
		EmailVerifiedAt: &verifiedAt,
	}

	if err := h.userRepo.Create(newUser); err != nil {
		// The same name taken by a Google registration saved since the check above (ACC-E11).
		if errors.Is(err, postgres.ErrUsernameAlreadyExists) {
			h.log.Warn("google registration refused: the name is already in use")
			c.JSON(http.StatusConflict, gin.H{
				"error": "Username is already in use",
				"code":  "USERNAME_ALREADY_EXISTS",
			})
			return
		}
		// The email is checked first, as the password register does (ACC-E15, ACC-E3); then the
		// Google identity (ACC-E29). Both also when the other account is saved at the same time.
		if errors.Is(err, postgres.ErrEmailAlreadyExists) {
			h.log.Warn("google registration refused: the email already has an account")
			c.JSON(http.StatusConflict, gin.H{
				"error": "User with this email already exists",
				"code":  "EMAIL_ALREADY_EXISTS",
			})
			return
		}
		if errors.Is(err, postgres.ErrGoogleIdentityAlreadyExists) {
			h.log.Warn("google registration refused: the google identity already has an account")
			c.JSON(http.StatusConflict, gin.H{
				"error": "An account with this Google identity already exists",
				"code":  "GOOGLE_IDENTITY_ALREADY_EXISTS",
			})
			return
		}
		h.log.Error("failed to create google user", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create user",
			"code":  "INTERNAL_ERROR",
		})
		return
	}

	token, err := auth.GenerateToken(newUser.ID, newUser.Email, newUser.Role)
	if err != nil {
		h.log.Error("failed to generate JWT after registration", "error", err, "user_id", newUser.ID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate token",
			"code":  "INTERNAL_ERROR",
		})
		return
	}

	h.log.Info("google user registered successfully", "user_id", newUser.ID)
	c.JSON(http.StatusCreated, gin.H{
		"token": token,
		"user": gin.H{
			"id":             newUser.ID,
			"email":          newUser.Email,
			"username":       newUser.Name,
			"email_verified": newUser.IsEmailVerified(),
		},
	})
}
