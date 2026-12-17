package participant

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Role represents user roles in the system
type Role string

const (
	RoleAdmin       Role = "admin"
	RoleParticipant Role = "participant"
)

// String returns the string representation of the role
func (r Role) String() string {
	return string(r)
}

// IsValid checks if the role is valid
func (r Role) IsValid() bool {
	return r == RoleAdmin || r == RoleParticipant
}

// User represents a system user (admin or participant)
type User struct {
	ID           uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	Name         string    `json:"name" gorm:"not null"`
	LastName     string    `json:"lastname" gorm:"column:lastname"`
	Email        string    `json:"email" gorm:"uniqueIndex;not null"`
	PasswordHash *string   `json:"-" gorm:"column:password_hash"`
	GoogleID     *string   `json:"google_id,omitempty" gorm:"column:google_id;uniqueIndex"`
	Role         Role      `json:"role" gorm:"type:varchar(20);not null;default:'participant'"`
	// The recovery link: only the SHA-256 hash of its token is stored (GAR-22), one per account.
	PasswordResetTokenHash *string    `json:"-" gorm:"column:password_reset_token_hash;uniqueIndex"`
	PasswordResetExpiresAt *time.Time `json:"-" gorm:"column:password_reset_expires_at"`
	// EmailVerifiedAt is when the email was verified: with the verification link, with Google or
	// with the password reset link (ACC-13, ACC-15). Nil while unverified.
	EmailVerifiedAt *time.Time `json:"-" gorm:"column:email_verified_at"`
	// The verification link: only the SHA-256 hash of its token is stored, one per account.
	EmailVerificationTokenHash *string    `json:"-" gorm:"column:email_verification_token_hash;uniqueIndex"`
	EmailVerificationExpiresAt *time.Time `json:"-" gorm:"column:email_verification_expires_at"`
	EmailVerificationSentAt    *time.Time `json:"-" gorm:"column:email_verification_sent_at"`
	// SessionsValidFrom: a session issued before it is not valid (INV-15).
	SessionsValidFrom *time.Time `json:"-" gorm:"column:sessions_valid_from"`
	// NamePending: the account was linked to Google by its email while the email was not verified,
	// so its name was chosen by whoever registered the email; the owner chooses one (ACC-16).
	NamePending bool `json:"-" gorm:"column:name_pending;not null;default:false"`
	// LinkRemovedPassword: the link with Google removed the password while the name is still to
	// choose, so the notice of ACC-12 is still due after the name (ACC-16).
	LinkRemovedPassword bool      `json:"-" gorm:"column:link_removed_password;not null;default:false"`
	CreatedAt           time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

// TableName overrides the table name used by GORM
func (User) TableName() string {
	return "users"
}

// BeforeCreate sets a UUID before creating the record
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	return nil
}

// NewUser creates a new user with default values
func NewUser(name, lastName, email string, role Role) *User {
	return &User{
		ID:        uuid.New(),
		Name:      name,
		LastName:  lastName,
		Email:     email,
		Role:      role,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// NewParticipant creates a new participant user
func NewParticipant(name, lastName, email string) *User {
	return NewUser(name, lastName, email, RoleParticipant)
}

// NewAdmin creates a new admin user
func NewAdmin(name, lastName, email string) *User {
	return NewUser(name, lastName, email, RoleAdmin)
}

// GetFullName returns the full name of the user
func (u *User) GetFullName() string {
	if u.LastName == "" {
		return u.Name
	}
	return fmt.Sprintf("%s %s", u.Name, u.LastName)
}

// SetPassword hashes and sets the user's password
func (u *User) SetPassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	hashStr := string(hash)
	u.PasswordHash = &hashStr
	return nil
}

// absentPasswordHash is what an account without a password is compared against, so a sign-in
// attempt costs the same whether the account has a password or not (ACC-E4, DEC-31).
var absentPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("no password"), bcrypt.DefaultCost)

// CheckPassword verifies if the provided password matches the hash
func (u *User) CheckPassword(password string) bool {
	if u.PasswordHash == nil || *u.PasswordHash == "" {
		_ = bcrypt.CompareHashAndPassword(absentPasswordHash, []byte(password))
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(password))
	return err == nil
}

// GeneratePasswordResetToken returns a new random token for the recovery link (32 bytes, hex),
// valid for 1 hour (CRED-03), and keeps on the account only its hash: the token itself is never
// stored (GAR-22).
func (u *User) GeneratePasswordResetToken() (string, error) {
	token, hash, expires, err := NewPasswordResetToken(time.Now())
	if err != nil {
		return "", err
	}
	u.PasswordResetTokenHash = &hash
	u.PasswordResetExpiresAt = &expires
	return token, nil
}

// PasswordResetTTL is how long a recovery link lasts (CRED-03).
const PasswordResetTTL = time.Hour

// NewPasswordResetToken returns a new random token for the recovery link (32 bytes, hex), the
// hash under which it is stored (GAR-22), and its expiry, counted from requestedAt: the moment the
// request arrived, so the link of a later request always expires later (GAR-24). The expiry is
// truncated to microseconds, the precision the database keeps, so it compares exactly once saved.
func NewPasswordResetToken(requestedAt time.Time) (token, hash string, expiresAt time.Time, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", time.Time{}, fmt.Errorf("failed to generate reset token: %w", err)
	}
	token = hex.EncodeToString(b)
	return token, HashPasswordResetToken(token), requestedAt.Add(PasswordResetTTL).Truncate(time.Microsecond), nil
}

// HashPasswordResetToken is the SHA-256 hash, in hex, under which a reset token is stored and
// looked up (GAR-22).
func HashPasswordResetToken(token string) string {
	return hashToken(token)
}

// ClearPasswordResetToken consumes the reset link after its use.
func (u *User) ClearPasswordResetToken() {
	u.PasswordResetTokenHash = nil
	u.PasswordResetExpiresAt = nil
}

// IsPasswordResetTokenValid tells whether the account has a reset link that has not expired.
func (u *User) IsPasswordResetTokenValid() bool {
	return u.PasswordResetTokenHash != nil &&
		u.PasswordResetExpiresAt != nil &&
		time.Now().Before(*u.PasswordResetExpiresAt)
}

// IsEmailVerified tells whether the account proved it receives its email (DEC-16).
func (u *User) IsEmailVerified() bool {
	return u.EmailVerifiedAt != nil
}

// NewEmailVerificationToken returns a random token for the verification link (256 bits, hex) and
// the hash under which it is stored: the token itself is never stored.
func NewEmailVerificationToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("failed to generate verification token: %w", err)
	}
	token = hex.EncodeToString(b)
	return token, HashEmailVerificationToken(token), nil
}

// HashEmailVerificationToken is the SHA-256 hash, in hex, under which a verification token is stored.
func HashEmailVerificationToken(token string) string {
	return hashToken(token)
}

// hashToken is how every link token is stored: its SHA-256 hash in hex, never the token.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// UpdateRole safely updates the user role with validation
func (u *User) UpdateRole(newRole Role) error {
	if !newRole.IsValid() {
		return fmt.Errorf("invalid role: %s", newRole)
	}
	u.Role = newRole
	u.UpdatedAt = time.Now()
	return nil
}

// IsAdmin checks if the user has admin role
func (u *User) IsAdmin() bool {
	return u.Role == RoleAdmin
}

// Validate checks if the user data is valid
func (u *User) Validate() error {
	if u.Name == "" {
		return fmt.Errorf("name is required")
	}
	if u.Email == "" {
		return fmt.Errorf("email is required")
	}
	// TODO: Add email format validation using regex
	// Example: regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !u.Role.IsValid() {
		return fmt.Errorf("role must be 'admin' or 'participant', got: %s", u.Role)
	}
	return nil
}

// Implement common.UserInterface to avoid circular imports
func (u *User) GetID() uuid.UUID {
	return u.ID
}

func (u *User) GetName() string {
	return u.Name
}

// UserWithEventRole represents a user with their role in a specific event
type UserWithEventRole struct {
	User
	EventRole string `json:"event_role"` // Role from event_participants table (creator/participant)
	// JoinedAt is when the account registered in the event (event_participants.joined_at, INS-04).
	JoinedAt time.Time `json:"joined_at"`
}
