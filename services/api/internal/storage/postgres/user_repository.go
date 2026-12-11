package postgres

import (
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// ErrGoogleIdentityAlreadyLinked is returned by LinkGoogleIdentity when the account already has a
// Google identity, linked before or by a simultaneous sign-in (GAR-18).
var ErrGoogleIdentityAlreadyLinked = errors.New("account already has a google identity linked")

// ErrGoogleIdentityAlreadyExists is returned by Create when the email has no account but the Google
// identity already has one, with another email (ACC-E29).
var ErrGoogleIdentityAlreadyExists = errors.New("an account with this google identity already exists")

// ErrUsernameAlreadyExists is returned by Create when the name chosen for a Google account is
// already used by another account (ACC-11, ACC-E11), also one saved at the same time.
var ErrUsernameAlreadyExists = errors.New("an account with this name already exists")

// PostgresUserRepository implements UserRepository using GORM
type PostgresUserRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresUserRepository creates a new PostgreSQL user repository
func NewPostgresUserRepository(db *gorm.DB) *PostgresUserRepository {
	return &PostgresUserRepository{
		db:  db,
		log: logger.Repository("user"),
	}
}

func (r *PostgresUserRepository) Create(user *participant.User) error {
	r.log.Debug("Creating user")

	// Validate user before creating
	if err := user.Validate(); err != nil {
		r.log.Error("User validation failed", "error", err)
		return fmt.Errorf("user validation failed: %w", err)
	}

	err := r.db.Transaction(func(tx *gorm.DB) error {
		// The name of a Google account cannot be another account's (ACC-11) and no index enforces
		// it, since accounts with a password may share names: two Google registrations of the same
		// name are serialised by a lock on the name, and the second sees the first one's account.
		if user.GoogleID != nil {
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "account-name:"+user.Name).Error; err != nil {
				return fmt.Errorf("lock the account name: %w", err)
			}
			var named int64
			if err := tx.Model(&participant.User{}).Where("name = ?", user.Name).Count(&named).Error; err != nil {
				return fmt.Errorf("failed to check username existence: %w", err)
			}
			if named > 0 {
				return ErrUsernameAlreadyExists
			}
		}

		// Check if user with email already exists
		var existingUser participant.User
		if err := tx.Where("email = ?", user.Email).First(&existingUser).Error; err == nil {
			return ErrEmailAlreadyExists
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("failed to check existing user: %w", err)
		}
		return tx.Create(user).Error
	})
	if errors.Is(err, ErrUsernameAlreadyExists) || errors.Is(err, ErrEmailAlreadyExists) {
		r.log.Warn("account not created", "reason", err)
		return err
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			// A simultaneous registration committed first: the unique indexes refused it (GAR-10).
			return r.existingAccountError(user, err)
		}
		r.log.Error("Failed to create user", "error", err)
		return fmt.Errorf("failed to create user: %w", err)
	}

	r.log.Info("User created successfully", "id", user.ID)
	return nil
}

// existingAccountError tells which account the unique indexes found when a create was refused:
// the email is checked first (ACC-E15), then the Google identity (ACC-E29). Whichever index the
// database checked first, the answer is the same.
func (r *PostgresUserRepository) existingAccountError(user *participant.User, createErr error) error {
	var count int64
	if err := r.db.Model(&participant.User{}).Where("email = ?", user.Email).Count(&count).Error; err != nil {
		r.log.Error("Failed to check existing user", "error", err)
		return fmt.Errorf("failed to check existing user: %w", err)
	}
	if count > 0 {
		r.log.Warn("User with email already exists")
		return ErrEmailAlreadyExists
	}
	if user.GoogleID != nil {
		if err := r.db.Model(&participant.User{}).Where("google_id = ?", *user.GoogleID).Count(&count).Error; err != nil {
			r.log.Error("Failed to check existing google identity", "error", err)
			return fmt.Errorf("failed to check existing google identity: %w", err)
		}
		if count > 0 {
			r.log.Warn("User with google identity already exists")
			return ErrGoogleIdentityAlreadyExists
		}
	}
	r.log.Error("Failed to create user", "error", createErr)
	return fmt.Errorf("failed to create user: %w", createErr)
}

func (r *PostgresUserRepository) GetByID(id string) (*participant.User, error) {
	r.log.Debug("retrieving user by ID", "user_id", id)

	userID, err := uuid.Parse(id)
	if err != nil {
		r.log.Error("Invalid user ID format", "id", id, "error", err)
		return nil, errors.New("invalid user ID format")
	}

	var user participant.User
	if err := r.db.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("User not found", "id", id)
			return nil, errors.New("user not found")
		}
		r.log.Error("Failed to get user by ID", "id", id, "error", err)
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}

	r.log.Debug("User retrieved successfully", "id", user.ID)
	return &user, nil
}

func (r *PostgresUserRepository) GetByEmail(email string) (*participant.User, error) {
	r.log.Debug("retrieving user by email")

	if email == "" {
		r.log.Error("empty email provided")
		return nil, errors.New("email cannot be empty")
	}

	var user participant.User
	if err := r.db.Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("User not found")
			return nil, ErrUserNotFound
		}
		r.log.Error("Failed to get user by email", "error", err)
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}

	r.log.Debug("User retrieved successfully", "id", user.ID)
	return &user, nil
}

func (r *PostgresUserRepository) GetByGoogleID(googleID string) (*participant.User, error) {
	r.log.Debug("retrieving user by google_id", "google_id", googleID)

	if googleID == "" {
		return nil, errors.New("google_id cannot be empty")
	}

	var user participant.User
	if err := r.db.Where("google_id = ?", googleID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("User not found", "google_id", googleID)
			return nil, errors.New("user not found")
		}
		r.log.Error("Failed to get user by google_id", "google_id", googleID, "error", err)
		return nil, fmt.Errorf("failed to get user by google_id: %w", err)
	}

	r.log.Debug("User retrieved successfully", "id", user.ID, "google_id", googleID)
	return &user, nil
}

func (r *PostgresUserRepository) GetAll() ([]*participant.User, error) {
	var users []*participant.User
	if err := r.db.Find(&users).Error; err != nil {
		r.log.Error("Failed to get all users", "error", err)
		return nil, err
	}

	r.log.Debug("Retrieved all users", "count", len(users))
	return users, nil
}

func (r *PostgresUserRepository) GetAllPaginated(params PaginationParams) (*PaginatedResult, error) {
	r.log.Debug("retrieving users with pagination", "page", params.Page, "page_size", params.PageSize)

	// Set default values
	if params.Page <= 0 {
		params.Page = 1
	}
	if params.PageSize <= 0 {
		params.PageSize = 10
	}
	if params.PageSize > 100 {
		params.PageSize = 100 // Maximum page size limit
	}

	offset := (params.Page - 1) * params.PageSize

	// Get total count
	var total int64
	if err := r.db.Model(&participant.User{}).Count(&total).Error; err != nil {
		r.log.Error("failed to count users", "error", err)
		return nil, fmt.Errorf("failed to count users: %w", err)
	}

	// Get paginated users
	var users []*participant.User
	if err := r.db.Offset(offset).Limit(params.PageSize).
		Order("created_at DESC").
		Find(&users).Error; err != nil {
		r.log.Error("failed to retrieve paginated users", "error", err)
		return nil, fmt.Errorf("failed to retrieve paginated users: %w", err)
	}

	totalPages := int((total + int64(params.PageSize) - 1) / int64(params.PageSize))

	result := &PaginatedResult{
		Data:       users,
		Total:      total,
		Page:       params.Page,
		PageSize:   params.PageSize,
		TotalPages: totalPages,
	}

	r.log.Debug("paginated users retrieved successfully",
		"page", params.Page,
		"page_size", params.PageSize,
		"total", total,
		"total_pages", totalPages,
		"returned_count", len(users))

	return result, nil
}

// LinkGoogleIdentity is a single conditional UPDATE: the row lock taken by the subquery makes a
// simultaneous link wait, and once it commits the condition on google_id no longer holds, so only
// one identity is ever stored, and the password, the verification of the email and the sessions
// issued before now go with the same write (GAR-18, INV-15). The subquery returns whether the row
// had a password before the update.
func (r *PostgresUserRepository) LinkGoogleIdentity(userID uuid.UUID, googleID string, now time.Time) (bool, error) {
	var hadPassword []bool
	err := r.db.Raw(`
		UPDATE users AS u
		SET google_id = ?, password_hash = NULL,
		    email_verified_at = COALESCE(u.email_verified_at, ?),
		    email_verification_token_hash = NULL, email_verification_expires_at = NULL,
		    sessions_valid_from = ?, updated_at = NOW()
		FROM (
			SELECT id, (password_hash IS NOT NULL AND password_hash <> '') AS had_password
			FROM users WHERE id = ? FOR UPDATE
		) AS old
		WHERE u.id = old.id AND u.google_id IS NULL
		RETURNING old.had_password`, googleID, now, now, userID).Scan(&hadPassword).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			// The identity was stored on this account (or another) by a simultaneous sign-in.
			return false, ErrGoogleIdentityAlreadyLinked
		}
		r.log.Error("failed to link google identity", "id", userID, "error", err)
		return false, fmt.Errorf("failed to link google identity: %w", err)
	}
	if len(hadPassword) == 0 {
		return false, ErrGoogleIdentityAlreadyLinked
	}
	r.log.Info("google identity linked", "id", userID, "password_removed", hadPassword[0])
	return hadPassword[0], nil
}

func (r *PostgresUserRepository) Delete(id string) error {
	r.log.Debug("deleting user", "user_id", id)

	userID, err := uuid.Parse(id)
	if err != nil {
		r.log.Error("invalid user ID format", "user_id", id, "error", err)
		return errors.New("invalid user ID format")
	}

	// Start a transaction for safe deletion
	tx := r.db.Begin()
	if tx.Error != nil {
		r.log.Error("failed to start transaction for user deletion", "user_id", id, "error", tx.Error)
		return fmt.Errorf("failed to start transaction: %w", tx.Error)
	}

	// Check if user exists
	var user participant.User
	if err := tx.First(&user, userID).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Warn("attempted to delete non-existent user", "user_id", id)
			return errors.New("user not found")
		}
		r.log.Error("failed to check user existence for deletion", "user_id", id, "error", err)
		return fmt.Errorf("failed to check user existence: %w", err)
	}

	// Remove from event participations first (many-to-many relationship)
	if err := tx.Exec("DELETE FROM event_participants WHERE user_id = ?", userID).Error; err != nil {
		tx.Rollback()
		r.log.Error("failed to remove user from event participations", "user_id", id, "error", err)
		return fmt.Errorf("failed to remove user from event participations: %w", err)
	}

	// Note: We don't delete user's votes, assignments, or attachments as they are important for data integrity
	// Those should be soft-deleted or archived if needed, or handled by cascade rules

	// Delete the user
	if err := tx.Delete(&user).Error; err != nil {
		tx.Rollback()
		r.log.Error("failed to delete user", "user_id", id, "error", err)
		return fmt.Errorf("failed to delete user: %w", err)
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		r.log.Error("failed to commit user deletion transaction", "user_id", id, "error", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	r.log.Info("user deleted successfully", "user_id", id)
	return nil
}

func (r *PostgresUserRepository) GetEventParticipants(eventID string) ([]*participant.UserWithEventRole, error) {
	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("Invalid event ID format", "eventID", eventID, "error", err)
		return nil, errors.New("invalid event ID format")
	}

	// Query that selects user data along with their event role
	// IMPORTANT: Exclude the event creator from participants list
	// The creator should not be counted as a participant for voting purposes
	type userWithRole struct {
		ID        uuid.UUID
		Name      string
		LastName  string `gorm:"column:lastname"`
		Email     string
		Role      string
		EventRole string `gorm:"column:event_role"`
		JoinedAt  time.Time
		CreatedAt time.Time
		UpdatedAt time.Time
	}

	var usersWithRoles []userWithRole
	if err := r.db.Table("users").
		Select("users.id, users.name, users.lastname, users.email, users.role, event_participants.role as event_role, event_participants.joined_at, users.created_at, users.updated_at").
		Joins("JOIN event_participants ON users.id = event_participants.user_id").
		Joins("JOIN events ON events.id = event_participants.event_id").
		Where("event_participants.event_id = ?", eventUUID).
		Where("users.id != events.author_id"). // Exclude event creator
		Scan(&usersWithRoles).Error; err != nil {
		r.log.Error("Failed to get event participants", "eventID", eventID, "error", err)
		return nil, err
	}

	// Convert to UserWithEventRole
	result := make([]*participant.UserWithEventRole, len(usersWithRoles))
	for i, u := range usersWithRoles {
		result[i] = &participant.UserWithEventRole{
			User: participant.User{
				ID:        u.ID,
				Name:      u.Name,
				LastName:  u.LastName,
				Email:     u.Email,
				Role:      participant.Role(u.Role),
				CreatedAt: u.CreatedAt,
				UpdatedAt: u.UpdatedAt,
			},
			EventRole: u.EventRole,
			JoinedAt:  u.JoinedAt,
		}
	}

	r.log.Debug("Retrieved event participants (excluding creator)", "eventID", eventID, "count", len(result))
	return result, nil
}

func (r *PostgresUserRepository) GetEventParticipantsPaginated(eventID string, params PaginationParams) (*PaginatedResult, error) {
	r.log.Debug("retrieving event participants with pagination", "event_id", eventID, "page", params.Page, "page_size", params.PageSize)

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, errors.New("invalid event ID format")
	}

	// Set default values
	if params.Page <= 0 {
		params.Page = 1
	}
	if params.PageSize <= 0 {
		params.PageSize = 10
	}
	if params.PageSize > 100 {
		params.PageSize = 100 // Maximum page size limit
	}

	offset := (params.Page - 1) * params.PageSize

	// Get total count of participants for this event (excluding event creator)
	var total int64
	if err := r.db.Model(&participant.User{}).
		Joins("JOIN event_participants ON users.id = event_participants.user_id").
		Joins("JOIN events ON events.id = event_participants.event_id").
		Where("event_participants.event_id = ?", eventUUID).
		Where("users.id != events.author_id"). // Exclude event creator
		Count(&total).Error; err != nil {
		r.log.Error("failed to count event participants", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to count event participants: %w", err)
	}

	// Get paginated participants (excluding event creator)
	var users []*participant.User
	if err := r.db.Joins("JOIN event_participants ON users.id = event_participants.user_id").
		Joins("JOIN events ON events.id = event_participants.event_id").
		Where("event_participants.event_id = ?", eventUUID).
		Where("users.id != events.author_id"). // Exclude event creator
		Offset(offset).Limit(params.PageSize).
		Order("event_participants.joined_at DESC").
		Find(&users).Error; err != nil {
		r.log.Error("failed to retrieve paginated event participants", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to retrieve paginated event participants: %w", err)
	}

	totalPages := int((total + int64(params.PageSize) - 1) / int64(params.PageSize))

	result := &PaginatedResult{
		Data:       users,
		Total:      total,
		Page:       params.Page,
		PageSize:   params.PageSize,
		TotalPages: totalPages,
	}

	r.log.Debug("paginated event participants retrieved successfully",
		"event_id", eventID,
		"page", params.Page,
		"page_size", params.PageSize,
		"total", total,
		"total_pages", totalPages,
		"returned_count", len(users))

	return result, nil
}

// UsernameExists checks if a user with the given username (Name field) already exists.
func (r *PostgresUserRepository) UsernameExists(username string) (bool, error) {
	r.log.Debug("checking if username exists")

	if username == "" {
		return false, errors.New("username cannot be empty")
	}

	var count int64
	if err := r.db.Model(&participant.User{}).Where("name = ?", username).Count(&count).Error; err != nil {
		r.log.Error("failed to check username existence", "error", err)
		return false, fmt.Errorf("failed to check username existence: %w", err)
	}

	exists := count > 0
	r.log.Debug("username existence check completed", "exists", exists)
	return exists, nil
}

// SavePasswordResetToken saves the reset link of the account: the hash of its token, its expiry,
// never the token (GAR-22), and requestedAt, the moment its request arrived. A new link replaces the
// previous one (ACC-05), but only if it comes from a request later than the last one that saved a
// link: the links are saved after the answer, possibly out of order, so the link of the last
// request is the one that stays (GAR-24). That moment is kept when the link is used
// (ClearPasswordResetToken does not clear it), so an earlier request processed after the later link
// was used is refused too. The condition is in the same UPDATE, so two concurrent saves are decided
// by the database. saved is false when the account already saved the link of a later request (or
// no longer exists): this one was discarded.
func (r *PostgresUserRepository) SavePasswordResetToken(userID uuid.UUID, tokenHash string, requestedAt, expiresAt time.Time) (saved bool, err error) {
	// The precision the database keeps, so the moment compares exactly once saved.
	requestedAt = requestedAt.Truncate(time.Microsecond)
	res := r.db.Exec(`
		UPDATE users
		SET password_reset_token_hash = ?, password_reset_expires_at = ?, password_reset_requested_at = ?,
		    updated_at = NOW()
		WHERE id = ? AND (password_reset_requested_at IS NULL OR password_reset_requested_at < ?)`,
		tokenHash, expiresAt, requestedAt, userID, requestedAt)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// ErrResetTokenInvalid: the account no longer has the reset link that was used: it was already
// used, or a later request replaced it (ACC-E7).
var ErrResetTokenInvalid = errors.New("invalid or expired reset token")

// ClearPasswordResetToken consumes the reset link whose token has tokenHash and saves the new
// password hash, and in the same write marks the email verified and invalidates the sessions issued
// before now (ACC-06, ACC-15, INV-15, GAR-20): the reset link proved the email belongs to whoever
// sets the password. The write is conditioned on the account still having that link: if it was
// used meanwhile, or a later request replaced it, nothing changes and it returns
// ErrResetTokenInvalid, so a link serves once (ACC-05) and the link of a later request is never
// cleared by an earlier one (GAR-24). The moment of the request that saved the link stays, so a
// link of an earlier request is still refused afterwards (GAR-24).
func (r *PostgresUserRepository) ClearPasswordResetToken(user *participant.User, tokenHash string, now time.Time) error {
	res := r.db.Exec(`
		UPDATE users
		SET password_hash = ?, password_reset_token_hash = NULL, password_reset_expires_at = NULL,
		    email_verified_at = COALESCE(email_verified_at, ?),
		    email_verification_token_hash = NULL, email_verification_expires_at = NULL,
		    sessions_valid_from = ?, updated_at = NOW()
		WHERE id = ? AND password_reset_token_hash = ?`, user.PasswordHash, now, now, user.ID, tokenHash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrResetTokenInvalid
	}
	return nil
}

// GetByResetTokenHash finds the account whose pending reset link has the token with tokenHash
// (GAR-22): the caller hashes the token of the link, the database never sees it.
func (r *PostgresUserRepository) GetByResetTokenHash(tokenHash string) (*participant.User, error) {
	r.log.Debug("retrieving user by reset token")

	var user participant.User
	if err := r.db.Where("password_reset_token_hash = ?", tokenHash).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("invalid or expired reset token")
		}
		r.log.Error("failed to get user by reset token", "error", err)
		return nil, fmt.Errorf("failed to get user by reset token: %w", err)
	}

	return &user, nil
}

// EmailExists checks if a user with the given email already exists
func (r *PostgresUserRepository) EmailExists(email string) (bool, error) {
	r.log.Debug("checking if email exists")

	if email == "" {
		return false, errors.New("email cannot be empty")
	}

	var count int64
	if err := r.db.Model(&participant.User{}).Where("email = ?", email).Count(&count).Error; err != nil {
		r.log.Error("failed to check email existence", "error", err)
		return false, fmt.Errorf("failed to check email existence: %w", err)
	}

	exists := count > 0
	r.log.Debug("email existence check completed", "exists", exists)
	return exists, nil
}

// IsEventParticipant checks if a user is a participant in the given event
func (r *PostgresUserRepository) IsEventParticipant(userID, eventID string) (bool, error) {
	r.log.Debug("checking if user is event participant", "user_id", userID, "event_id", eventID)

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		r.log.Error("invalid user ID format", "user_id", userID, "error", err)
		return false, errors.New("invalid user ID format")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return false, errors.New("invalid event ID format")
	}

	var count int64
	if err := r.db.Table("event_participants").
		Where("user_id = ? AND event_id = ?", userUUID, eventUUID).
		Count(&count).Error; err != nil {
		r.log.Error("failed to check event participation", "user_id", userID, "event_id", eventID, "error", err)
		return false, fmt.Errorf("failed to check event participation: %w", err)
	}

	isParticipant := count > 0
	r.log.Debug("event participation check completed", "user_id", userID, "event_id", eventID, "is_participant", isParticipant)
	return isParticipant, nil
}

// GetUserStatistics returns statistics about a user's participation
func (r *PostgresUserRepository) GetUserStatistics(userID string) (map[string]interface{}, error) {
	r.log.Debug("getting user statistics", "user_id", userID)

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		r.log.Error("invalid user ID format", "user_id", userID, "error", err)
		return nil, errors.New("invalid user ID format")
	}

	// Check if user exists
	var user participant.User
	if err := r.db.First(&user, userUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Error("user not found for statistics", "user_id", userID)
			return nil, errors.New("user not found")
		}
		r.log.Error("failed to check user existence for statistics", "user_id", userID, "error", err)
		return nil, fmt.Errorf("failed to check user existence: %w", err)
	}

	stats := make(map[string]interface{})

	// Count events participated in
	var eventCount int64
	if err := r.db.Table("event_participants").
		Where("user_id = ?", userUUID).
		Count(&eventCount).Error; err != nil {
		r.log.Error("failed to count user events", "user_id", userID, "error", err)
		return nil, fmt.Errorf("failed to count user events: %w", err)
	}
	stats["total_events"] = eventCount

	// Count attachments uploaded
	var attachmentCount int64
	if err := r.db.Table("attachments").
		Where("participant_id = ?", userUUID).
		Count(&attachmentCount).Error; err != nil {
		r.log.Error("failed to count user attachments", "user_id", userID, "error", err)
		return nil, fmt.Errorf("failed to count user attachments: %w", err)
	}
	stats["total_attachments"] = attachmentCount

	// Count votes cast
	var voteCount int64
	if err := r.db.Table("votes").
		Where("voter_id = ?", userUUID).
		Count(&voteCount).Error; err != nil {
		r.log.Error("failed to count user votes", "user_id", userID, "error", err)
		return nil, fmt.Errorf("failed to count user votes: %w", err)
	}
	stats["total_votes"] = voteCount

	// Count assignments received
	var assignmentCount int64
	if err := r.db.Table("assignments").
		Where("participant_id = ?", userUUID).
		Count(&assignmentCount).Error; err != nil {
		r.log.Error("failed to count user assignments", "user_id", userID, "error", err)
		return nil, fmt.Errorf("failed to count user assignments: %w", err)
	}
	stats["total_assignments"] = assignmentCount

	stats["user_id"] = userID
	stats["email"] = user.Email
	stats["name"] = user.Name

	r.log.Debug("user statistics retrieved successfully", "user_id", userID, "stats", stats)
	return stats, nil
}
