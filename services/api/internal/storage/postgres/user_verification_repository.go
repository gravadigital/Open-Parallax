package postgres

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

var (
	// ErrEmailAlreadyExists is returned when an account with the email exists (ACC-E3).
	ErrEmailAlreadyExists = errors.New("an account with this email already exists")
	// ErrEmailSend wraps the failure to send the verification email: nothing was saved (GAR-21).
	ErrEmailSend = errors.New("the verification email could not be sent")
	// ErrVerificationTokenInvalid: no account has the token, or it was already used (ACC-E17).
	ErrVerificationTokenInvalid = errors.New("invalid verification token")
	// ErrVerificationTokenExpired: the link expired (ACC-E18).
	ErrVerificationTokenExpired = errors.New("expired verification token")
	// ErrEmailAlreadyVerified: the account already verified its email (ACC-E20).
	ErrEmailAlreadyVerified = errors.New("email already verified")
	// ErrUserNotFound: no account has the id.
	ErrUserNotFound = errors.New("user not found")
)

// VerificationTooSoonError says another link was asked before the interval between links (ACC-E19).
type VerificationTooSoonError struct {
	RetryAfter time.Duration
}

func (e *VerificationTooSoonError) Error() string {
	return fmt.Sprintf("another verification email was sent less than the interval ago; retry in %s", e.RetryAfter)
}

// EmailVerification is a new verification link to store: the hash of its token and when it expires.
type EmailVerification struct {
	TokenHash string
	ExpiresAt time.Time
	SentAt    time.Time
}

// CreateWithEmailVerification saves the account with its verification link, sends the email and
// only then commits; if send fails nothing is saved (GAR-21). With verification nil (emails
// disabled) the account is saved without a link and send is not called.
func (r *PostgresUserRepository) CreateWithEmailVerification(user *participant.User, verification *EmailVerification, send func() error) error {
	if err := user.Validate(); err != nil {
		return fmt.Errorf("user validation failed: %w", err)
	}
	if verification != nil {
		user.EmailVerificationTokenHash = &verification.TokenHash
		user.EmailVerificationExpiresAt = &verification.ExpiresAt
		user.EmailVerificationSentAt = &verification.SentAt
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&participant.User{}).Where("email = ?", user.Email).Count(&count).Error; err != nil {
			return fmt.Errorf("failed to check existing user: %w", err)
		}
		if count > 0 {
			return ErrEmailAlreadyExists
		}
		if err := tx.Create(user).Error; err != nil {
			// A simultaneous sign-up with the same email committed first (ACC-E3).
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && strings.Contains(pgErr.ConstraintName, "email") {
				return ErrEmailAlreadyExists
			}
			return fmt.Errorf("failed to create user: %w", err)
		}
		if verification == nil {
			return nil
		}
		if err := send(); err != nil {
			return fmt.Errorf("%w: %v", ErrEmailSend, err)
		}
		return nil
	})
	if err != nil {
		if verification != nil {
			user.EmailVerificationTokenHash, user.EmailVerificationExpiresAt, user.EmailVerificationSentAt = nil, nil, nil
		}
		r.log.Warn("user not created", "email", user.Email, "error", err)
		return err
	}
	r.log.Info("User created successfully", "id", user.ID, "email", user.Email, "verification_sent", verification != nil)
	return nil
}

// VerifyEmail consumes the verification link whose token has tokenHash: in one write it marks the
// email verified and deletes the token (ACC-13). It does not touch the sessions.
func (r *PostgresUserRepository) VerifyEmail(tokenHash string, now time.Time) (uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.Raw(`
		UPDATE users
		SET email_verified_at = COALESCE(email_verified_at, ?),
		    email_verification_token_hash = NULL,
		    email_verification_expires_at = NULL,
		    updated_at = NOW()
		WHERE email_verification_token_hash = ? AND email_verification_expires_at > ?
		RETURNING id`, now, tokenHash, now).Scan(&ids).Error
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to verify email: %w", err)
	}
	if len(ids) == 1 {
		r.log.Info("email verified", "user_id", ids[0])
		return ids[0], nil
	}
	var expired int64
	if err := r.db.Model(&participant.User{}).Where("email_verification_token_hash = ?", tokenHash).Count(&expired).Error; err != nil {
		return uuid.Nil, fmt.Errorf("failed to look up verification token: %w", err)
	}
	if expired > 0 {
		return uuid.Nil, ErrVerificationTokenExpired
	}
	return uuid.Nil, ErrVerificationTokenInvalid
}

// RenewEmailVerification replaces the account's verification link with a new one and sends it,
// within one transaction that holds the account row: two simultaneous requests cannot both pass
// the interval, and if send fails the previous link stays as it was (ACC-14, ACC-E19, ACC-E20).
func (r *PostgresUserRepository) RenewEmailVerification(userID uuid.UUID, verification EmailVerification, interval time.Duration, send func() error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var user participant.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", userID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrUserNotFound
			}
			return fmt.Errorf("failed to read user: %w", err)
		}
		if user.IsEmailVerified() {
			return ErrEmailAlreadyVerified
		}
		if user.EmailVerificationSentAt != nil {
			if next := user.EmailVerificationSentAt.Add(interval); verification.SentAt.Before(next) {
				return &VerificationTooSoonError{RetryAfter: next.Sub(verification.SentAt)}
			}
		}
		if err := tx.Model(&participant.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
			"email_verification_token_hash": verification.TokenHash,
			"email_verification_expires_at": verification.ExpiresAt,
			"email_verification_sent_at":    verification.SentAt,
		}).Error; err != nil {
			return fmt.Errorf("failed to save verification token: %w", err)
		}
		if err := send(); err != nil {
			return fmt.Errorf("%w: %v", ErrEmailSend, err)
		}
		return nil
	})
}

// SessionsValidFrom returns the moment from which the account's sessions are valid (nil: all of
// them), read from the database on every request with a session (GAR-20). found is false when no
// account has the id.
func (r *PostgresUserRepository) SessionsValidFrom(userID uuid.UUID) (validFrom *time.Time, found bool, err error) {
	var rows []struct{ SessionsValidFrom *time.Time }
	if err := r.db.Raw(`SELECT sessions_valid_from FROM users WHERE id = ?`, userID).Scan(&rows).Error; err != nil {
		return nil, false, fmt.Errorf("failed to read sessions_valid_from: %w", err)
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	return rows[0].SessionsValidFrom, true, nil
}
