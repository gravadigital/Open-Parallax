package postgres

import (
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// ErrEventNotPrivate means the operation is only for a private event and the event is public
// (EVE-E28).
var ErrEventNotPrivate = errors.New("the event is not private")

// ErrInvitationNotFound means the invitation does not exist in the event's list, or was already
// removed from it.
var ErrInvitationNotFound = errors.New("invitation not found")

// ErrNoPrivateAccess means that, once the event row was locked, the account had no access of its
// own to the private event: it did not bring the current invitation code and its verified email is
// not in the list (INV-17, GAR-30).
var ErrNoPrivateAccess = errors.New("no access to the private event")

// InvitationStageError means the list of invitees was edited out of creation and participation, or
// with the event cancelled (EVE-E27).
type InvitationStageError struct {
	Stage     event.Stage
	Cancelled bool
}

func (e *InvitationStageError) Error() string {
	return fmt.Sprintf("the invitees can only be edited in creation or participation, not cancelled (current: %s, cancelled: %t)", e.Stage, e.Cancelled)
}

// InvitationLimitError means the emails added would leave the list above Max emails not removed;
// Count is how many it had (EVE-E26, INV-18).
type InvitationLimitError struct{ Max, Count int }

func (e *InvitationLimitError) Error() string {
	return fmt.Sprintf("the invitees would exceed the maximum of %d (current: %d)", e.Max, e.Count)
}

// PrivateAccess is the access of their own an account has to a private event: registered in it,
// or with its verified email in the list of invitees (EVE-18, EVE-E22).
type PrivateAccess struct {
	Registered bool
	Invited    bool
}

// RegistrationAccess is what a registration brings to reach a private event: the invitation code of
// the request, and whether the caller is an admin, who registers only with an invitation of their
// own (INS-E24, INV-17).
type RegistrationAccess struct {
	InvitationCode string
	Admin          bool
}

// Any reports whether the account reaches the event by itself.
func (a PrivateAccess) Any() bool { return a.Registered || a.Invited }

// InvitationRepository keeps the invitation code and the list of invitees of a private event, and
// answers whether an account reaches one (api.event, #156).
type InvitationRepository interface {
	// PrivateEventAccess reports whether the account is registered in the event and whether its
	// verified email is in the event's list (not removed), without telling upper from lower case.
	PrivateEventAccess(eventID, userID uuid.UUID) (PrivateAccess, error)
	// RegenerateInvitationCode replaces the code of a private event under the event row's lock and
	// returns the new one; ErrEventNotPrivate for a public event (EVE-17, EVE-E28, GAR-30).
	RegenerateInvitationCode(eventID uuid.UUID) (string, error)
	// ListInvitations returns the invitees not removed, oldest first; none for a public event.
	ListInvitations(eventID uuid.UUID) ([]event.Invitation, error)
	// AddInvitations adds the emails (already normalized) under the event row's lock: an email
	// already in the list does not change, a removed one comes back without a new notice. It returns
	// ErrEventNotPrivate, *InvitationStageError or *InvitationLimitError and adds nothing then
	// (EVE-18, EVE-E26, EVE-E27, EVE-E28, INV-18, GAR-30).
	AddInvitations(eventID uuid.UUID, emails []string, max int, now time.Time) error
	// RemoveInvitation marks the invitation removed under the event row's lock;
	// ErrInvitationNotFound when it is not in the list (EVE-18, GAR-30).
	RemoveInvitation(eventID, invitationID uuid.UUID, now time.Time) error
	// ClaimPendingInvitations marks as notified, in one write, the invitees of the list that never
	// got the invitation email and returns them, so each one is sent at most once (NOT-13).
	ClaimPendingInvitations(eventID uuid.UUID, now time.Time) ([]event.Invitation, error)
	// UnclaimInvitation leaves an invitation whose email could not be sent as not notified.
	UnclaimInvitation(invitationID uuid.UUID) error
}

// PostgresInvitationRepository implements InvitationRepository with GORM.
type PostgresInvitationRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresInvitationRepository creates the invitation repository.
func NewPostgresInvitationRepository(db *gorm.DB) *PostgresInvitationRepository {
	return &PostgresInvitationRepository{db: db, log: logger.Repository("invitation")}
}

// privateAccessQuery answers, for an event and an account, whether the account is registered in it
// and whether its verified email is in the event's list.
const privateAccessQuery = `SELECT
	EXISTS (SELECT 1 FROM event_participants WHERE event_id = @event AND user_id = @user) AS registered,
	EXISTS (SELECT 1 FROM event_invitations i JOIN users u ON u.id = @user
		WHERE i.event_id = @event AND i.removed_at IS NULL
		  AND u.email_verified_at IS NOT NULL AND i.email = lower(u.email)) AS invited`

func privateAccessIn(tx *gorm.DB, eventID, userID uuid.UUID) (PrivateAccess, error) {
	var access PrivateAccess
	err := tx.Raw(privateAccessQuery, map[string]any{"event": eventID, "user": userID}).
		Row().Scan(&access.Registered, &access.Invited)
	if err != nil {
		return PrivateAccess{}, fmt.Errorf("read private access: %w", err)
	}
	return access, nil
}

func (r *PostgresInvitationRepository) PrivateEventAccess(eventID, userID uuid.UUID) (PrivateAccess, error) {
	return privateAccessIn(r.db, eventID, userID)
}

// lockedEvent is what the invitation operations read of the event once its row is locked.
type lockedEvent struct {
	Stage       event.Stage
	Visibility  event.Visibility
	IsCancelled bool
}

func lockEvent(tx *gorm.DB, eventID uuid.UUID) (lockedEvent, error) {
	var e lockedEvent
	var stage, visibility string
	err := tx.Raw(`SELECT stage, visibility, is_cancelled FROM events WHERE id = ? FOR UPDATE`, eventID).
		Row().Scan(&stage, &visibility, &e.IsCancelled)
	if err != nil {
		return lockedEvent{}, fmt.Errorf("lock event: %w", err)
	}
	e.Stage, e.Visibility = event.Stage(stage), event.Visibility(visibility)
	return e, nil
}

func (r *PostgresInvitationRepository) RegenerateInvitationCode(eventID uuid.UUID) (string, error) {
	var code string
	err := r.db.Transaction(func(tx *gorm.DB) error {
		e, err := lockEvent(tx, eventID)
		if err != nil {
			return err
		}
		if e.Visibility != event.VisibilityPrivate {
			return ErrEventNotPrivate
		}
		if code, err = event.NewInvitationCode(); err != nil {
			return fmt.Errorf("generate invitation code: %w", err)
		}
		return tx.Exec(`UPDATE events SET invitation_code = ?, updated_at = NOW() WHERE id = ?`, code, eventID).Error
	})
	if err != nil {
		return "", err
	}
	r.log.Info("invitation code regenerated", "event_id", eventID)
	return code, nil
}

func (r *PostgresInvitationRepository) ListInvitations(eventID uuid.UUID) ([]event.Invitation, error) {
	var list []event.Invitation
	err := r.db.Where("event_id = ? AND removed_at IS NULL", eventID).
		Order("invited_at ASC, email ASC").Find(&list).Error
	return list, err
}

// editableInvitations checks, with the event row locked, that its list may be edited (EVE-E27,
// EVE-E28).
func editableInvitations(e lockedEvent) error {
	if e.Visibility != event.VisibilityPrivate {
		return ErrEventNotPrivate
	}
	if e.IsCancelled || (e.Stage != event.StageCreation && e.Stage != event.StageParticipation) {
		return &InvitationStageError{Stage: e.Stage, Cancelled: e.IsCancelled}
	}
	return nil
}

func (r *PostgresInvitationRepository) AddInvitations(eventID uuid.UUID, emails []string, max int, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		e, err := lockEvent(tx, eventID)
		if err != nil {
			return err
		}
		if err := editableInvitations(e); err != nil {
			return err
		}
		var active []string
		if err := tx.Raw(`SELECT email FROM event_invitations WHERE event_id = ? AND removed_at IS NULL`, eventID).
			Scan(&active).Error; err != nil {
			return fmt.Errorf("read invitees: %w", err)
		}
		inList := make(map[string]bool, len(active))
		for _, email := range active {
			inList[email] = true
		}
		var added []string
		for _, email := range emails {
			if !inList[email] {
				inList[email] = true
				added = append(added, email)
			}
		}
		if len(active)+len(added) > max {
			return &InvitationLimitError{Max: max, Count: len(active)}
		}
		for _, email := range added {
			// A removed invitation comes back with its notice as it was: never sent twice (DEC-57).
			if err := tx.Exec(`INSERT INTO event_invitations (event_id, email, invited_at) VALUES (?, ?, ?)
				ON CONFLICT (event_id, email) DO UPDATE SET removed_at = NULL, invited_at = EXCLUDED.invited_at`,
				eventID, email, now).Error; err != nil {
				return fmt.Errorf("add invitee: %w", err)
			}
		}
		if len(added) > 0 {
			r.log.Info("invitees added", "event_id", eventID, "added", len(added))
		}
		return nil
	})
}

func (r *PostgresInvitationRepository) RemoveInvitation(eventID, invitationID uuid.UUID, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		e, err := lockEvent(tx, eventID)
		if err != nil {
			return err
		}
		if err := editableInvitations(e); err != nil {
			return err
		}
		res := tx.Exec(`UPDATE event_invitations SET removed_at = ? WHERE id = ? AND event_id = ? AND removed_at IS NULL`,
			now, invitationID, eventID)
		if res.Error != nil {
			return fmt.Errorf("remove invitee: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrInvitationNotFound
		}
		r.log.Info("invitee removed", "event_id", eventID, "invitation_id", invitationID)
		return nil
	})
}

func (r *PostgresInvitationRepository) ClaimPendingInvitations(eventID uuid.UUID, now time.Time) ([]event.Invitation, error) {
	var claimed []event.Invitation
	err := r.db.Raw(`UPDATE event_invitations SET notified_at = ?
		WHERE event_id = ? AND notified_at IS NULL AND removed_at IS NULL
		RETURNING id, event_id, email, invited_at, notified_at`, now, eventID).Scan(&claimed).Error
	return claimed, err
}

func (r *PostgresInvitationRepository) UnclaimInvitation(invitationID uuid.UUID) error {
	return r.db.Exec(`UPDATE event_invitations SET notified_at = NULL WHERE id = ?`, invitationID).Error
}
