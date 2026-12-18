package handlers

import (
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/email"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// userMailer is what the account handlers send by email; *email.EmailService in production.
type userMailer interface {
	Enabled() bool
	SendEmailVerification(toEmail, verifyURL string, ttlHours int) error
	SendPasswordResetEmail(toEmail, resetURL string) error
}

// invalidPasswordMessage is the only text INVALID_PASSWORD answers (ACC-E2): the reason the
// hashing library gives stays in the log (NFR-04).
const invalidPasswordMessage = "The password must have at least 8 characters and at most 72 bytes"

type UserHandler struct {
	userRepo  postgres.UserRepository
	eventRepo postgres.EventRepository
	// attachmentRepo, voteRepo and resultsRepo feed my_status in scope=all.
	attachmentRepo postgres.AttachmentRepository
	voteRepo       postgres.VoteRepository
	resultsRepo    postgres.VotingResultsRepository
	emailService   userMailer
	config         *config.Config
	log            *log.Logger
	// now is the clock of the verification links, the recovery links and the credential changes.
	now func() time.Time
	// recoveries counts the recovery requests still being processed after their answer (ACC-05).
	recoveries sync.WaitGroup
}

func NewUserHandler(userRepo postgres.UserRepository, eventRepo postgres.EventRepository, attachmentRepo postgres.AttachmentRepository, voteRepo postgres.VoteRepository, resultsRepo postgres.VotingResultsRepository, emailService *email.EmailService, cfg *config.Config) *UserHandler {
	return &UserHandler{
		userRepo:       userRepo,
		eventRepo:      eventRepo,
		attachmentRepo: attachmentRepo,
		voteRepo:       voteRepo,
		resultsRepo:    resultsRepo,
		emailService:   emailService,
		config:         cfg,
		log:            logger.Handler("user"),
		now:            time.Now,
	}
}

// userPayload is the account as the api returns it after creating it or signing in: it says
// whether the email is verified (DEC-16).
func userPayload(u *participant.User) gin.H {
	return gin.H{
		"id":             u.ID.String(),
		"name":           u.Name,
		"lastname":       u.LastName,
		"email":          u.Email,
		"role":           u.Role.String(),
		"created_at":     u.CreatedAt,
		"email_verified": u.IsEmailVerified(),
		// The account was recovered with Google with its email unverified: the owner chooses the
		// name before entering (ACC-16).
		"name_required": u.NamePending,
	}
}

// newEmailVerification makes a verification link that expires after the configured TTL, and the
// URL of the web that opens it.
func (h *UserHandler) newEmailVerification() (*postgres.EmailVerification, string, error) {
	token, hash, err := participant.NewEmailVerificationToken()
	if err != nil {
		return nil, "", err
	}
	now := h.now()
	v := &postgres.EmailVerification{
		TokenHash: hash,
		ExpiresAt: now.Add(time.Duration(h.config.EmailVerification.TTLHours) * time.Hour),
		SentAt:    now,
	}
	return v, h.config.Server.FrontendURL + "/verify-email?token=" + token, nil
}

type CreateUserRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=100"`
	LastName string `json:"lastname,omitempty"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

type AuthenticateUserRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// CreateUser handles POST /api/v1/users
func (h *UserHandler) CreateUser(c *gin.Context) {
	h.log.Debug("received create user request")

	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Error("invalid request payload for create user", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	// Check if user already exists
	existingUser, err := h.userRepo.GetByEmail(req.Email)
	if err == nil && existingUser != nil {
		h.log.Warn("attempt to register with existing email")
		c.JSON(http.StatusConflict, gin.H{
			"error": "User with this email already exists",
			"code":  "EMAIL_ALREADY_EXISTS",
		})
		return
	}

	// Create new user
	user := &participant.User{
		Name:     req.Name,
		LastName: req.LastName,
		Email:    req.Email,
		Role:     participant.RoleParticipant, // All users are participants by default
	}

	// Hash password
	if err := user.SetPassword(req.Password); err != nil {
		h.log.Warn("password rejected", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": invalidPasswordMessage,
			"code":  "INVALID_PASSWORD",
		})
		return
	}

	// The account and its verification link are saved only once the email is sent (GAR-21). With
	// emails disabled it is saved unverified and without a link (DEC-19).
	var verification *postgres.EmailVerification
	var verifyURL string
	if h.emailService.Enabled() {
		verification, verifyURL, err = h.newEmailVerification()
		if err != nil {
			h.log.Error("failed to generate the verification token", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to generate the verification token",
				"code":  "TOKEN_GENERATION_ERROR",
			})
			return
		}
	}
	err = h.userRepo.CreateWithEmailVerification(user, verification, func() error {
		return h.emailService.SendEmailVerification(user.Email, verifyURL, h.config.EmailVerification.TTLHours)
	})
	switch {
	case errors.Is(err, postgres.ErrEmailAlreadyExists):
		c.JSON(http.StatusConflict, gin.H{
			"error": "User with this email already exists",
			"code":  "EMAIL_ALREADY_EXISTS",
		})
		return
	case errors.Is(err, postgres.ErrEmailSend):
		h.log.Error("account not created: the verification email could not be sent", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "The verification email could not be sent; the account was not created",
			"code":  "EMAIL_SEND_ERROR",
		})
		return
	case err != nil:
		h.log.Error("failed to create user", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create user",
			"code":  "CREATION_ERROR",
		})
		return
	}

	h.log.Info("user created successfully", "user_id", user.ID)

	// Generate JWT token for new user
	token, err := auth.GenerateToken(user.ID, user.Email, user.Role)
	if err != nil {
		h.log.Error("failed to generate token for new user", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate authentication token",
			"code":  "TOKEN_GENERATION_ERROR",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "User created successfully",
		"token":   token,
		"user":    userPayload(user),
	})
}

// AuthenticateUser handles POST /api/v1/users/authenticate
func (h *UserHandler) AuthenticateUser(c *gin.Context) {
	h.log.Debug("received authenticate user request")

	var req AuthenticateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Error("invalid request payload for authenticate user", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	// ACC-E4: a missing account, an account without a password (Google, or created by an event
	// sign-up) and a wrong password get one and the same answer, so nobody learns which emails have
	// an account or of which kind (DEC-31). The password is checked in every case, at the same cost.
	existingUser, err := h.userRepo.GetByEmail(req.Email)
	if err != nil || existingUser == nil {
		existingUser = &participant.User{}
	}
	if !existingUser.CheckPassword(req.Password) {
		h.log.Warn("authentication failed: no account, no password or a wrong password")
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Invalid email or password",
			"code":  "INVALID_CREDENTIALS",
		})
		return
	}

	h.log.Info("user authenticated successfully", "user_id", existingUser.ID)

	// Generate JWT token
	token, err := auth.GenerateToken(existingUser.ID, existingUser.Email, existingUser.Role)
	if err != nil {
		h.log.Error("failed to generate token", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate authentication token",
			"code":  "TOKEN_GENERATION_ERROR",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "User authenticated successfully",
		"token":   token,
		"user":    userPayload(existingUser),
	})
}

// GetUser handles GET /api/v1/users/:user_id: a user reads their own account, an administrator
// any account (ACC-08). Anyone else is refused before looking the account up, so the answer does
// not tell whether it exists (ACC-E23).
func (h *UserHandler) GetUser(c *gin.Context) {
	userIDStr := c.Param("user_id")

	sessionUserID, _ := c.Get("user_id")
	role, _ := auth.GetUserRoleFromContext(c)
	if self, _ := sessionUserID.(string); self != userIDStr && role != participant.RoleAdmin {
		h.log.Warn("user attempting to read another user's account", "authenticated_user", sessionUserID, "requested_user", userIDStr)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You can only read your own account",
			"code":  "FORBIDDEN",
		})
		return
	}

	user, err := h.userRepo.GetByID(userIDStr)
	if err != nil {
		h.log.Error("failed to get user", "error", err, "user_id", userIDStr)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "User not found",
			"code":  "USER_NOT_FOUND",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":         user.ID.String(),
			"name":       user.Name,
			"lastname":   user.LastName,
			"email":      user.Email,
			"role":       user.Role.String(),
			"created_at": user.CreatedAt,
		},
	})
}

// GetUserEvents handles GET /api/v1/users/:user_id/events
// Returns all events where the user is a participant (not creator)
func (h *UserHandler) GetUserEvents(c *gin.Context) {
	requestedUserID := c.Param("user_id")
	h.log.Debug("received get user events request", "user_id", requestedUserID)

	// Get authenticated user from JWT
	authenticatedUserID, exists := c.Get("user_id")
	if !exists {
		h.log.Warn("no user_id in context (missing authentication)")
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Unauthorized: No valid authentication token",
			"code":  "NO_AUTH_TOKEN",
		})
		return
	}

	switch scope := c.Query("scope"); scope {
	case "", "participating":
		// Historical behavior, handled below.
	case "all":
		h.getAllUserEvents(c, authenticatedUserID.(string), requestedUserID)
		return
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid scope",
			"code":    "INVALID_PAYLOAD",
			"details": "scope must be one of: participating, all",
		})
		return
	}

	// Verify user can only access their own events
	if authenticatedUserID.(string) != requestedUserID {
		h.log.Warn("user attempting to access another user's events",
			"authenticated_user", authenticatedUserID,
			"requested_user", requestedUserID)
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Unauthorized: You can only view your own events",
			"code":  "UNAUTHORIZED_ACCESS",
		})
		return
	}

	// Get events from repository
	events, err := h.eventRepo.GetUserParticipatingEvents(requestedUserID)
	if err != nil {
		h.log.Error("failed to retrieve user events", "user_id", requestedUserID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve user events",
			"code":  "RETRIEVAL_ERROR",
		})
		return
	}

	// Transform events to response format
	organizers := organizersOf(h.userRepo, events)
	response := make([]gin.H, 0, len(events))
	for _, evt := range events {
		response = append(response, gin.H{
			"id":          evt.ID.String(),
			"name":        evt.Name,
			"title":       evt.Name, // For frontend compatibility
			"description": evt.Description,
			"stage":       evt.Stage.String(),
			"start_date":  evt.StartDate,
			"date":        evt.StartDate, // For frontend compatibility
			"end_date":    evt.EndDate,
			"organizer":   organizers[evt.ID],
			"category":    string(evt.Category),
			"author_id":   evt.AuthorID.String(),
			"creator_id":  evt.AuthorID.String(), // For frontend compatibility
			"created_at":  evt.CreatedAt,
			"updated_at":  evt.UpdatedAt,
		})
	}

	h.log.Info("user events retrieved successfully", "user_id", requestedUserID, "count", len(events))
	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// getAllUserEvents answers GET /users/:user_id/events?scope=all: the events the
// user organizes plus the ones they take part in, with their role and, for
// participations, their progress. Related data is read in batches, one query
// per table, never per event.
func (h *UserHandler) getAllUserEvents(c *gin.Context, authenticatedUserID, requestedUserID string) {
	isAdmin := false
	if role, err := auth.GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		isAdmin = true
	}
	if authenticatedUserID != requestedUserID && !isAdmin {
		h.log.Warn("user attempting scope=all on another user's events",
			"authenticated_user", authenticatedUserID,
			"requested_user", requestedUserID)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You can only view your own events",
			"code":  "FORBIDDEN",
		})
		return
	}

	userID, err := uuid.Parse(requestedUserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid user_id format",
			"code":  "INVALID_USER_ID",
		})
		return
	}

	fail := func(what string, err error) {
		h.log.Error("failed to retrieve user events", "user_id", requestedUserID, "step", what, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve user events",
			"code":  "RETRIEVAL_ERROR",
		})
	}

	organized, err := h.eventRepo.GetByAuthor(requestedUserID)
	if err != nil {
		fail("organized events", err)
		return
	}
	participating, err := h.eventRepo.GetUserParticipatingEvents(requestedUserID)
	if err != nil {
		fail("participating events", err)
		return
	}

	// The two sets never overlap: participating excludes the user's own events.
	events := make([]*event.Event, 0, len(organized)+len(participating))
	events = append(events, organized...)
	events = append(events, participating...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].CreatedAt.After(events[j].CreatedAt) })

	if len(events) == 0 {
		c.JSON(http.StatusOK, gin.H{"data": []gin.H{}})
		return
	}

	allIDs := make([]string, 0, len(events))
	participantIDs := make([]string, 0, len(participating))
	resultIDs := []string{}
	for _, evt := range events {
		allIDs = append(allIDs, evt.ID.String())
		if evt.AuthorID != userID {
			participantIDs = append(participantIDs, evt.ID.String())
			if evt.Stage == event.StageResult {
				resultIDs = append(resultIDs, evt.ID.String())
			}
		}
	}

	counts, err := h.eventRepo.CountParticipantsByEventIDs(allIDs)
	if err != nil {
		fail("participant counts", err)
		return
	}
	attachments, err := h.attachmentRepo.GetByParticipantAndEventIDs(requestedUserID, participantIDs)
	if err != nil {
		fail("attachments", err)
		return
	}
	assignments, err := h.voteRepo.GetAssignmentsByParticipantAndEventIDs(requestedUserID, participantIDs)
	if err != nil {
		fail("assignments", err)
		return
	}
	results, err := h.resultsRepo.GetByEventIDs(resultIDs)
	if err != nil {
		fail("voting results", err)
		return
	}

	attachmentByEvent := make(map[uuid.UUID]bool, len(attachments))
	for _, att := range attachments {
		attachmentByEvent[att.EventID] = true
	}
	assignmentByEvent := make(map[uuid.UUID]*vote.Assignment, len(assignments))
	for _, a := range assignments {
		assignmentByEvent[a.EventID] = a
	}
	resultsByEvent := make(map[uuid.UUID]*vote.VotingResults, len(results))
	for _, r := range results {
		resultsByEvent[r.EventID] = r
	}

	organizers := organizersOf(h.userRepo, events)
	response := make([]gin.H, 0, len(events))
	for _, evt := range events {
		role := "creator"
		var myStatus gin.H
		if evt.AuthorID != userID {
			role = "participant"
			myStatus = buildMyStatus(evt, userID, attachmentByEvent[evt.ID], assignmentByEvent[evt.ID], resultsByEvent[evt.ID])
		}

		response = append(response, gin.H{
			"id":                               evt.ID.String(),
			"name":                             evt.Name,
			"title":                            evt.Name,
			"description":                      evt.Description,
			"stage":                            evt.Stage.String(),
			"start_date":                       evt.StartDate,
			"date":                             evt.StartDate,
			"end_date":                         evt.EndDate,
			"organizer":                        organizers[evt.ID],
			"author_id":                        evt.AuthorID.String(),
			"creator_id":                       evt.AuthorID.String(),
			"created_at":                       evt.CreatedAt,
			"updated_at":                       evt.UpdatedAt,
			"role":                             role,
			"max_participants":                 evt.MaxParticipants,
			"participants_count":               counts[evt.ID.String()],
			"participation_estimated_end_date": formatDatePtr(evt.ParticipationEstimatedEndDate),
			"voting_estimated_end_date":        formatDatePtr(evt.VotingEstimatedEndDate),
			"is_paused":                        evt.IsPaused,
			"is_cancelled":                     evt.IsCancelled,
			"cover_color":                      string(evt.CoverColor),
			"category":                         string(evt.Category),
			"visibility":                       string(evt.Visibility),
			"my_status":                        myStatus,
		})
	}

	h.log.Info("user events (scope=all) retrieved successfully", "user_id", requestedUserID, "count", len(events))
	c.JSON(http.StatusOK, gin.H{"data": response})
}

// buildMyStatus describes a participant's progress in evt. result_position and
// result_total stay nil outside the results stage, without stored results, or
// when the user does not appear in the adjusted ranking.
func buildMyStatus(evt *event.Event, userID uuid.UUID, hasAttachment bool, assignment *vote.Assignment, results *vote.VotingResults) gin.H {
	var position, total interface{}
	if evt.Stage == event.StageResult && results != nil {
		if pos, tot, ok := resultPosition(results, userID); ok {
			position, total = pos, tot
		}
	}
	return gin.H{
		"has_attachment":    hasAttachment,
		"has_assignment":    assignment != nil,
		"ranking_submitted": assignment != nil && assignment.IsCompleted,
		"result_position":   position,
		"result_total":      total,
	}
}

type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email"`
}

// forgotPasswordMessage is the only answer of a valid recovery request, whether the account exists
// or not (ACC-05).
const forgotPasswordMessage = "If that email is registered, a reset link has been sent."

// ForgotPassword handles POST /api/v1/users/forgot-password
// It answers right away, always the same, and does nothing that depends on the account inside the
// request: looking it up, generating and saving the link and sending the email happen afterwards,
// in the background, so the request takes the same whether the account exists or not (ACC-05,
// DEC-31). A failure there cannot reach the user: it is logged (ACC-E28).
func (h *UserHandler) ForgotPassword(c *gin.Context) {
	var req ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request payload",
			"code":  "INVALID_PAYLOAD",
		})
		return
	}

	// The link expires counting from now, when the request arrived, not from when the background
	// saves it: that keeps the link of the last request when two are saved out of order (GAR-24).
	requestedAt := h.now()
	email := req.Email
	h.recoveries.Add(1)
	go func() {
		defer h.recoveries.Done()
		h.sendPasswordReset(email, requestedAt)
	}()
	c.JSON(http.StatusOK, gin.H{"message": forgotPasswordMessage})
}

// sendPasswordReset does, after the answer, everything a recovery request needs from the account
// (ACC-05). Nothing of the attempted email reaches the log (NFR-04): only the account id, once found.
func (h *UserHandler) sendPasswordReset(email string, requestedAt time.Time) {
	user, err := h.userRepo.GetByEmail(email)
	if err != nil || user == nil {
		if err != nil && !errors.Is(err, postgres.ErrUserNotFound) {
			h.log.Error("failed to look up the account of a password reset request", "error", err)
		}
		return
	}

	token, tokenHash, expiresAt, err := participant.NewPasswordResetToken(requestedAt)
	if err != nil {
		h.log.Error("failed to generate password reset token", "user_id", user.ID, "error", err)
		return
	}
	saved, err := h.userRepo.SavePasswordResetToken(user.ID, tokenHash, requestedAt, expiresAt)
	if err != nil {
		h.log.Error("failed to save password reset token", "user_id", user.ID, "error", err)
		return
	}
	if !saved {
		// The account already saved the link of a later request, used or not: this one is not sent
		// (GAR-24).
		h.log.Info("password reset link discarded: a later request already saved one", "user_id", user.ID)
		return
	}

	if !h.emailService.Enabled() {
		h.log.Warn("password reset email not sent: emails are disabled", "user_id", user.ID)
		return
	}
	resetURL := h.config.Server.FrontendURL + "/reset-password?token=" + token
	if err := h.emailService.SendPasswordResetEmail(user.Email, resetURL); err != nil {
		h.log.Error("failed to send password reset email", "user_id", user.ID, "error", err)
		return
	}
	h.log.Info("password reset email sent", "user_id", user.ID)
}

// waitRecoveries waits for the recovery requests still being processed in the background.
func (h *UserHandler) waitRecoveries() {
	h.recoveries.Wait()
}

// ResetPasswordRequest carries the token of the recovery link: 64 hexadecimal characters, as the
// api issues them; anything else is refused before looking it up (ACC-E1). The validator's
// hexadecimal also takes a 0x/0X prefix, which no link has: excludesall=xX refuses it.
type ResetPasswordRequest struct {
	Token    string `json:"token" binding:"required,len=64,hexadecimal,excludesall=xX"`
	Password string `json:"password" binding:"required,min=8"`
}

// ResetPassword handles POST /api/v1/users/reset-password
// Validates the token and sets the new password.
func (h *UserHandler) ResetPassword(c *gin.Context) {
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	// Only the hash of the token is stored (GAR-22): the link is looked up by it.
	tokenHash := participant.HashPasswordResetToken(req.Token)
	user, err := h.userRepo.GetByResetTokenHash(tokenHash)
	if err != nil || user == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid or expired reset token",
			"code":  "INVALID_RESET_TOKEN",
		})
		return
	}

	if !user.IsPasswordResetTokenValid() {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Reset token has expired",
			"code":  "EXPIRED_RESET_TOKEN",
		})
		return
	}

	if err := user.SetPassword(req.Password); err != nil {
		h.log.Warn("password rejected", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": invalidPasswordMessage,
			"code":  "INVALID_PASSWORD",
		})
		return
	}

	user.ClearPasswordResetToken()

	// The same write verifies the email and invalidates the sessions issued before (ACC-06, INV-15).
	// It consumes the link only if the account still has it: one used meanwhile by another request,
	// or replaced by a later one, is refused (ACC-E7, GAR-24).
	if err := h.userRepo.ClearPasswordResetToken(user, tokenHash, h.now()); errors.Is(err, postgres.ErrResetTokenInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid or expired reset token",
			"code":  "INVALID_RESET_TOKEN",
		})
		return
	} else if err != nil {
		h.log.Error("failed to save new password", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update password",
			"code":  "DB_ERROR",
		})
		return
	}

	h.log.Info("password reset successfully", "user_id", user.ID)
	c.JSON(http.StatusOK, gin.H{"message": "Password updated successfully."})
}

// VerifyEmailRequest carries the token of the link: 64 hexadecimal characters, as the api issues
// them; anything else is refused before looking it up (ACC-E1). As in ResetPasswordRequest,
// excludesall=xX refuses the 0x/0X prefix the validator's hexadecimal takes.
type VerifyEmailRequest struct {
	Token string `json:"token" binding:"required,len=64,hexadecimal,excludesall=xX"`
}

// VerifyEmail handles POST /api/v1/users/verify-email: whoever opens the verification link, with
// or without a session, verifies the email of its account (ACC-13). The sessions do not change.
func (h *UserHandler) VerifyEmail(c *gin.Context) {
	var req VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	userID, err := h.userRepo.VerifyEmail(participant.HashEmailVerificationToken(req.Token), h.now())
	switch {
	case errors.Is(err, postgres.ErrVerificationTokenInvalid):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "The verification link does not exist or was already used",
			"code":  "INVALID_VERIFICATION_TOKEN",
		})
		return
	case errors.Is(err, postgres.ErrVerificationTokenExpired):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "The verification link expired",
			"code":  "EXPIRED_VERIFICATION_TOKEN",
		})
		return
	case err != nil:
		h.log.Error("failed to verify email", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to verify the email",
			"code":  "DB_ERROR",
		})
		return
	}

	h.log.Info("email verified", "user_id", userID)
	c.JSON(http.StatusOK, gin.H{
		"message":        "Email verified.",
		"user_id":        userID.String(),
		"email_verified": true,
	})
}

// ResendEmailVerification handles POST /api/v1/users/verification-email: the account of the
// session, with its email unverified, gets a new link that replaces the previous one, sent within
// the request, at most one per interval (ACC-14).
func (h *UserHandler) ResendEmailVerification(c *gin.Context) {
	userID, err := auth.GetUserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Invalid session"})
		return
	}
	user, err := h.userRepo.GetByID(userID.String())
	if err != nil {
		if strings.HasPrefix(err.Error(), "user not found") {
			h.log.Warn("verification email asked for an account that does not exist", "user_id", userID)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "The account of the session does not exist"})
			return
		}
		h.log.Error("failed to read the account of the session", "user_id", userID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to read the account",
			"code":  "DB_ERROR",
		})
		return
	}
	if user.IsEmailVerified() {
		c.JSON(http.StatusConflict, gin.H{
			"error": "The email is already verified",
			"code":  "EMAIL_ALREADY_VERIFIED",
		})
		return
	}
	if !h.emailService.Enabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Emails are disabled: the verification email cannot be sent",
			"code":  "EMAIL_DISABLED",
		})
		return
	}

	verification, verifyURL, err := h.newEmailVerification()
	if err != nil {
		h.log.Error("failed to generate the verification token", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate the verification token",
			"code":  "TOKEN_GENERATION_ERROR",
		})
		return
	}
	interval := time.Duration(h.config.EmailVerification.ResendIntervalSeconds) * time.Second
	err = h.userRepo.RenewEmailVerification(user.ID, *verification, interval, func() error {
		return h.emailService.SendEmailVerification(user.Email, verifyURL, h.config.EmailVerification.TTLHours)
	})
	var tooSoon *postgres.VerificationTooSoonError
	switch {
	case err == nil:
	case errors.As(err, &tooSoon):
		seconds := int(math.Ceil(tooSoon.RetryAfter.Seconds()))
		c.Header("Retry-After", strconv.Itoa(seconds))
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error":               "Another verification email was sent a moment ago",
			"code":                "VERIFICATION_EMAIL_TOO_SOON",
			"retry_after_seconds": seconds,
		})
		return
	case errors.Is(err, postgres.ErrEmailAlreadyVerified):
		c.JSON(http.StatusConflict, gin.H{
			"error": "The email is already verified",
			"code":  "EMAIL_ALREADY_VERIFIED",
		})
		return
	case errors.Is(err, postgres.ErrEmailSend):
		h.log.Error("the verification email could not be sent", "user_id", user.ID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "The verification email could not be sent",
			"code":  "EMAIL_SEND_ERROR",
		})
		return
	default:
		h.log.Error("failed to renew the verification link", "user_id", user.ID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save the verification link",
			"code":  "DB_ERROR",
		})
		return
	}

	h.log.Info("verification email sent again", "user_id", user.ID)
	c.JSON(http.StatusOK, gin.H{"message": "Verification email sent."})
}

// ChooseNameRequest is the body of POST /api/v1/users/name, with the same bounds as the name chosen
// when creating an account with Google (ACC-03, ACC-E1).
type ChooseNameRequest struct {
	Username string `json:"username" binding:"required,min=2,max=100,excludesall=\t\n\r"`
}

// ChooseName handles POST /api/v1/users/name: the account of the session, recovered with Google
// while its email was not verified, chooses its name (ACC-16). The name cannot be another account's
// (ACC-11, ACC-E11, GAR-26); an account with no name to choose keeps it (ACC-E30). The session is
// not touched: choosing the name does not change the credential (DEC-18).
func (h *UserHandler) ChooseName(c *gin.Context) {
	userID, err := auth.GetUserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "Invalid session"})
		return
	}
	var req ChooseNameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	name, ok := trimmedAccountName(c, req.Username)
	if !ok {
		return
	}

	switch err := h.userRepo.ChoosePendingName(userID, name); {
	case errors.Is(err, postgres.ErrUsernameAlreadyExists):
		c.JSON(http.StatusConflict, gin.H{
			"error": "Username is already in use",
			"code":  "USERNAME_ALREADY_EXISTS",
		})
		return
	case errors.Is(err, postgres.ErrNameNotPending):
		c.JSON(http.StatusConflict, gin.H{
			"error": "The account has no name to choose",
			"code":  "NAME_NOT_PENDING",
		})
		return
	case errors.Is(err, postgres.ErrUserNotFound):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "UNAUTHORIZED", "message": "The account of the session does not exist"})
		return
	case err != nil:
		h.log.Error("failed to choose the account name", "user_id", userID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save the name",
			"code":  "DB_ERROR",
		})
		return
	}

	user, err := h.userRepo.GetByID(userID.String())
	if err != nil {
		h.log.Error("failed to read the account after choosing its name", "user_id", userID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to read the account",
			"code":  "DB_ERROR",
		})
		return
	}
	h.log.Info("account name chosen", "user_id", userID)
	c.JSON(http.StatusOK, gin.H{"user": userPayload(user)})
}

// trimmedAccountName removes the spaces at the ends of a name chosen with Google, at creation or
// after recovering the account (ACC-03, ACC-16), and checks its bounds again without them: a name
// of only spaces is missing, and a padded name is the same name for its uniqueness (ACC-11). On a
// failure it answers 400 INVALID_PAYLOAD with the detail (ACC-E1) and returns false.
func trimmedAccountName(c *gin.Context, raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 2 || n > 100 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": "username: 2 to 100 characters without the spaces at the ends",
		})
		return "", false
	}
	return name, true
}
