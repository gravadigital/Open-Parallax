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

// ErrNameNotPending is returned by ChoosePendingName when the account has no name to choose (ACC-E30).
var ErrNameNotPending = errors.New("the account has no name to choose")

// GoogleLink is what LinkGoogleIdentity did besides storing the identity.
type GoogleLink struct {
	// PasswordRemoved: the account had a password, now removed (ACC-04, ACC-12).
	PasswordRemoved bool
	// NamePending: the email was not verified before the link, so the name is left to choose (ACC-16).
	NamePending bool
}

// lockAccountName serialises, within tx, every Google account that takes name (ACC-11, GAR-26).
func lockAccountName(tx *gorm.DB, name string) error {
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "account-name:"+name).Error; err != nil {
		return fmt.Errorf("lock the account name: %w", err)
	}
	return nil
}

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
			if err := lockAccountName(tx, user.Name); err != nil {
				return err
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

// GetByIDs reads the accounts of ids in one query; an id without an account is left out.
func (r *PostgresUserRepository) GetByIDs(ids []uuid.UUID) ([]*participant.User, error) {
	users := []*participant.User{}
	if len(ids) == 0 {
		return users, nil
	}
	if err := r.db.Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, fmt.Errorf("failed to get users by ID: %w", err)
	}
	return users, nil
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

// LinkGoogleIdentity is a single conditional UPDATE: the row lock taken by the subquery makes a
// simultaneous link wait, and once it commits the condition on google_id no longer holds, so only
// one identity is ever stored, and the password, the verification of the email, the name left to
// choose (and whether the link removed the password, for the notice after the name, ACC-12) and the
// sessions issued before now go with the same write (GAR-18, INV-15). The subquery
// returns whether the row had a password and a verified email before the update: the name is left
// to choose when the email was not verified (ACC-16).
func (r *PostgresUserRepository) LinkGoogleIdentity(userID uuid.UUID, googleID string, now time.Time) (GoogleLink, error) {
	var rows []struct {
		HadPassword   bool
		WasUnverified bool
	}
	err := r.db.Raw(`
		UPDATE users AS u
		SET google_id = ?, password_hash = NULL,
		    email_verified_at = COALESCE(u.email_verified_at, ?),
		    email_verification_token_hash = NULL, email_verification_expires_at = NULL,
		    name_pending = (old.email_verified_at IS NULL),
		    link_removed_password = (old.email_verified_at IS NULL AND old.had_password),
		    sessions_valid_from = ?, updated_at = NOW()
		FROM (
			SELECT id, email_verified_at, (password_hash IS NOT NULL AND password_hash <> '') AS had_password
			FROM users WHERE id = ? FOR UPDATE
		) AS old
		WHERE u.id = old.id AND u.google_id IS NULL
		RETURNING old.had_password AS had_password, (old.email_verified_at IS NULL) AS was_unverified`,
		googleID, now, now, userID).Scan(&rows).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			// The identity was stored on this account (or another) by a simultaneous sign-in.
			return GoogleLink{}, ErrGoogleIdentityAlreadyLinked
		}
		r.log.Error("failed to link google identity", "id", userID, "error", err)
		return GoogleLink{}, fmt.Errorf("failed to link google identity: %w", err)
	}
	if len(rows) == 0 {
		return GoogleLink{}, ErrGoogleIdentityAlreadyLinked
	}
	link := GoogleLink{PasswordRemoved: rows[0].HadPassword, NamePending: rows[0].WasUnverified}
	r.log.Info("google identity linked", "id", userID, "password_removed", link.PasswordRemoved, "name_pending", link.NamePending)
	return link, nil
}

// ChoosePendingName saves the name the owner chose for an account recovered with Google whose email
// was not verified (ACC-16). Like a Google registration (Create), it takes the lock on the name and
// checks there that no other account uses it (ACC-11, GAR-26); the account itself may keep the name
// it has. The account's row is locked too, so of two choices for the same account only the first
// one is saved and the second finds no name to choose (ACC-E30).
func (r *PostgresUserRepository) ChoosePendingName(userID uuid.UUID, name string) error {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := lockAccountName(tx, name); err != nil {
			return err
		}
		var pending []bool
		if err := tx.Raw(`SELECT name_pending FROM users WHERE id = ? FOR UPDATE`, userID).Scan(&pending).Error; err != nil {
			return fmt.Errorf("read the account: %w", err)
		}
		if len(pending) == 0 {
			return ErrUserNotFound
		}
		if !pending[0] {
			return ErrNameNotPending
		}
		var named int64
		if err := tx.Model(&participant.User{}).Where("name = ? AND id <> ?", name, userID).Count(&named).Error; err != nil {
			return fmt.Errorf("failed to check username existence: %w", err)
		}
		if named > 0 {
			return ErrUsernameAlreadyExists
		}
		return tx.Exec(`UPDATE users SET name = ?, name_pending = FALSE, link_removed_password = FALSE, updated_at = NOW() WHERE id = ?`, name, userID).Error
	})
	switch {
	case errors.Is(err, ErrNameNotPending), errors.Is(err, ErrUsernameAlreadyExists), errors.Is(err, ErrUserNotFound):
		r.log.Warn("account name not chosen", "id", userID, "reason", err)
		return err
	case err != nil:
		r.log.Error("failed to choose the account name", "id", userID, "error", err)
		return fmt.Errorf("failed to choose the account name: %w", err)
	}
	r.log.Info("account name chosen", "id", userID)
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
