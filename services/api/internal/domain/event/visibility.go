package event

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql/driver"
	"encoding/base64"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Visibility tells who reaches an event: everyone (public) or only by invitation (private). It is
// chosen when the event is created and never changes (EVE-01, DEC-55).
type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
)

// VisibilityFromString parses a visibility; an empty value is public (EVE-01).
func VisibilityFromString(s string) (Visibility, bool) {
	switch s {
	case "", string(VisibilityPublic):
		return VisibilityPublic, true
	case string(VisibilityPrivate):
		return VisibilityPrivate, true
	default:
		return "", false
	}
}

// Scan implements sql.Scanner; a missing value is public (156-AC-01).
func (v *Visibility) Scan(value interface{}) error {
	switch s := value.(type) {
	case nil:
		*v = VisibilityPublic
	case string:
		*v = Visibility(s)
	case []byte:
		*v = Visibility(s)
	default:
		return fmt.Errorf("cannot scan %T into Visibility", value)
	}
	return nil
}

// Value implements driver.Valuer; the zero value is stored as public.
func (v Visibility) Value() (driver.Value, error) {
	if v == "" {
		return string(VisibilityPublic), nil
	}
	return string(v), nil
}

// IsPrivate reports whether the event is reached only by invitation.
func (e *Event) IsPrivate() bool {
	return e.Visibility == VisibilityPrivate
}

// invitationCodeBytes is the entropy of an invitation code: 192 bits, above the 128 the
// specification asks for (156-AC-02, DEC-T16).
const invitationCodeBytes = 24

// NewInvitationCode returns a fresh invitation code from the cryptographic generator, unrelated to
// any data of the event (156-AC-02). It is URL-safe, so it travels in a link.
func NewInvitationCode() (string, error) {
	b := make([]byte, invitationCodeBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// InvitationCodeMatches reports whether code is the current invitation code of a private event,
// comparing in constant time (EVE-16, EVE-17).
func (e *Event) InvitationCodeMatches(code string) bool {
	if !e.IsPrivate() || e.InvitationCode == nil || code == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(*e.InvitationCode), []byte(code)) == 1
}

// MaxInvitationEmailLength is the longest invited email the schema stores.
const MaxInvitationEmailLength = 255

// NormalizeInvitationEmail trims and lower-cases an invited email and checks its format: an
// invitation matches an account's email without telling upper from lower case (EVE-18). It
// reports false for an email that is not valid.
func NormalizeInvitationEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > MaxInvitationEmailLength {
		return "", false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" {
		return "", false
	}
	return email, true
}

// Invitation is an email invited to a private event (EVE-18). It is never deleted: removing it
// from the list marks it, so the same email is never notified twice (NOT-13, DEC-57).
type Invitation struct {
	ID         uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID    uuid.UUID  `json:"event_id" gorm:"type:uuid;not null"`
	Email      string     `json:"email" gorm:"not null"`
	InvitedAt  time.Time  `json:"invited_at" gorm:"not null"`
	NotifiedAt *time.Time `json:"notified_at"`
	RemovedAt  *time.Time `json:"-"`
}

// TableName overrides the table name used by GORM.
func (Invitation) TableName() string {
	return "event_invitations"
}
