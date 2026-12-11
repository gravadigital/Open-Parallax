package postgres

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/notification"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
)

// PaginationParams contains pagination parameters
type PaginationParams struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// PaginatedResult contains paginated results
type PaginatedResult struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

// SearchParams contains search and filtering parameters
type SearchParams struct {
	Query    string            `json:"query"`
	Filters  map[string]string `json:"filters"`
	SortBy   string            `json:"sort_by"`
	SortDesc bool              `json:"sort_desc"`
}

// RepositoryTransaction defines transaction interface for atomic operations
type RepositoryTransaction interface {
	Commit() error
	Rollback() error
}

// TransactionalRepository provides transaction support
type TransactionalRepository interface {
	BeginTransaction() (RepositoryTransaction, error)
}

// EventRepository define los metodos para interactuar con los eventos en la DB.
type EventRepository interface {
	Create(event *event.Event) error
	GetByID(id string) (*event.Event, error)
	GetAll() ([]*event.Event, error)
	GetAllPaginated(params PaginationParams) (*PaginatedResult, error)
	GetByAuthor(authorID string) ([]*event.Event, error)
	GetByParticipant(participantID string) ([]*event.Event, error)
	GetUserParticipatingEvents(userID string) ([]*event.Event, error)
	// CountParticipantsByEventIDs counts registered participants per event, the author excluded.
	// Events without participants may be absent from the map.
	CountParticipantsByEventIDs(eventIDs []string) (map[string]int, error)
	// UpdateDetails writes only the fields of an edit (EVE-05) and returns the event as stored. With
	// changes to the event data and the event out of creation and participation it writes nothing and
	// returns *EventDataNotEditableError (EVE-E9); with a new capacity lower than the registered
	// participants, *CapacityBelowRegisteredError (EVE-E10). It locks the event row (GAR-12).
	UpdateDetails(eventID string, changes EventChanges) (*event.Event, error)
	// RegisterParticipant registers the account in the event under the event row's lock (GAR-12,
	// GAR-25): *RegistrationStageError if the event is out of participation, ErrEventPausedOnRegistration
	// if it is paused, ErrAlreadyRegistered if the account already is registered, *CapacityReachedError
	// if the event is full.
	RegisterParticipant(eventID, userID string) error
	Delete(id string) error
	UpdateStage(eventID string, stage event.Stage) error
	UpdateStageWithEstimatedDate(eventID string, stage event.Stage, estimatedDate *time.Time) error
	UpdateEstimatedEndDate(eventID string, stage event.Stage, newDate time.Time) error
	AddParticipant(eventID, userID string) error
	AddParticipantWithRole(eventID, userID string, role event.EventParticipantRole) error
	GetParticipantRole(eventID, userID string) (*event.EventParticipantRole, error)
	IsEventCreator(eventID, userID string) (bool, error)
	IsEventParticipant(eventID, userID string) (bool, error)
	CancelEvent(eventID string) error
	PauseEvent(eventID string, paused bool) error
}

// UserRepository define los métodos para interactuar con los usuarios en la DB.
type UserRepository interface {
	Create(user *participant.User) error
	GetByID(id string) (*participant.User, error)
	GetByEmail(email string) (*participant.User, error)
	GetByGoogleID(googleID string) (*participant.User, error)
	GetAll() ([]*participant.User, error)
	GetAllPaginated(params PaginationParams) (*PaginatedResult, error)
	// LinkGoogleIdentity links googleID to the account and removes its password in one write, only
	// while the account has no Google identity (ACC-04, GAR-18). It reports whether a password was
	// removed, and returns ErrGoogleIdentityAlreadyLinked when the account already has one.
	// The same write marks the email verified and invalidates the sessions issued before now
	// (ACC-15, INV-15).
	LinkGoogleIdentity(userID uuid.UUID, googleID string, now time.Time) (passwordRemoved bool, err error)
	// CreateWithEmailVerification saves the account and its verification link, sends it with send
	// and commits only if it was sent (GAR-21); verification nil saves the account without a link.
	CreateWithEmailVerification(user *participant.User, verification *EmailVerification, send func() error) error
	// VerifyEmail consumes a verification link (ACC-13): ErrVerificationTokenInvalid or
	// ErrVerificationTokenExpired when it cannot.
	VerifyEmail(tokenHash string, now time.Time) (uuid.UUID, error)
	// RenewEmailVerification replaces the link and sends it, under the account's row lock (ACC-14):
	// ErrEmailAlreadyVerified, *VerificationTooSoonError, ErrEmailSend, ErrUserNotFound.
	RenewEmailVerification(userID uuid.UUID, verification EmailVerification, interval time.Duration, send func() error) error
	// SessionsValidFrom is read on every request with a session (GAR-20).
	SessionsValidFrom(userID uuid.UUID) (validFrom *time.Time, found bool, err error)
	Delete(id string) error
	GetEventParticipants(eventID string) ([]*participant.UserWithEventRole, error)
	GetEventParticipantsPaginated(eventID string, params PaginationParams) (*PaginatedResult, error)
	UsernameExists(username string) (bool, error)
	// GetByResetTokenHash finds the account with the pending reset link whose token has the hash (GAR-22).
	GetByResetTokenHash(tokenHash string) (*participant.User, error)
	// SavePasswordResetToken saves the reset link of the request that arrived at requestedAt unless
	// the account already saved the link of a later request, used or not (GAR-24); saved says
	// whether it did.
	SavePasswordResetToken(userID uuid.UUID, tokenHash string, requestedAt, expiresAt time.Time) (saved bool, err error)
	// ClearPasswordResetToken saves the new password, consumes the reset link with tokenHash, marks
	// the email verified and invalidates the sessions issued before now, in one write (ACC-06,
	// INV-15); ErrResetTokenInvalid if the account no longer has that link (ACC-E7, GAR-24).
	ClearPasswordResetToken(user *participant.User, tokenHash string, now time.Time) error
}

// AttachmentRepository define los métodos para interactuar con los archivos adjuntos
type AttachmentRepository interface {
	// Create returns an error wrapping ErrDuplicateAttachment when the participant already has a
	// proposal in the event (INV-13, GAR-16).
	Create(attachment *attachment.Attachment) error
	GetByID(id string) (*attachment.Attachment, error)
	GetByEventID(eventID string) ([]*attachment.Attachment, error)
	GetByEventIDPaginated(eventID string, params PaginationParams) (*PaginatedResult, error)
	GetByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*attachment.Attachment, error)
	Update(attachment *attachment.Attachment) error
	UpdatePartial(id string, updates map[string]interface{}) error
	Delete(id string) error
	UpdateVoteCount(id string, count int) error
}

// VoteRepository define los métodos para interactuar con los votos
type VoteRepository interface {
	Create(vote *vote.Vote) error
	GetByID(id string) (*vote.Vote, error)
	GetByEventID(eventID string) ([]*vote.Vote, error)
	GetByEventIDPaginated(eventID string, params PaginationParams) (*PaginatedResult, error)
	GetByVoterID(voterID string) ([]*vote.Vote, error)
	GetByVoterIDPaginated(voterID string, params PaginationParams) (*PaginatedResult, error)
	GetByAttachmentID(attachmentID string) ([]*vote.Vote, error)
	Update(vote *vote.Vote) error
	Delete(id string) error
	HasVoted(eventID, voterID string) (bool, error)

	// Assignment methods
	CreateAssignment(assignment *vote.Assignment) error
	GetAssignmentsByEventID(eventID string) ([]*vote.Assignment, error)
	GetAssignmentsByEventIDPaginated(eventID string, params PaginationParams) (*PaginatedResult, error)
	GetAssignmentByParticipant(eventID, participantID string) (*vote.Assignment, error)
	GetAssignmentsByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*vote.Assignment, error)
	UpdateAssignment(assignment *vote.Assignment) error
	ReplaceAssignmentVotes(assignmentID string, votes []*vote.Vote) (replaced bool, err error)
	DeleteAssignment(id string) error
}

// VotingConfigurationRepository define los métodos para interactuar con configuraciones de votación
type VotingConfigurationRepository interface {
	Create(config *vote.VotingConfiguration) error
	GetByID(id string) (*vote.VotingConfiguration, error)
	GetByEventID(eventID string) (*vote.VotingConfiguration, error)
	Update(config *vote.VotingConfiguration) error
	Delete(eventID string) error
	ValidateConfiguration(config *vote.VotingConfiguration) error
}

// VotingSetupRepository moves the event between the voting stages atomically: opening the voting
// writes the stage, the configuration and the assignments in a single transaction (GAR-07), and
// publishing the results writes the stage and the results in another one (GAR-17).
type VotingSetupRepository interface {
	OpenVoting(eventID string, estimatedDate *time.Time, config *vote.VotingConfiguration, assignments []*vote.Assignment) error
	// PublishResults moves the event from voting to results and runs calculate inside the same
	// transaction, so the stage and the stored results are written together or not at all. It
	// returns ErrNotInVoting when the event already left the voting stage, and calculate's error
	// unchanged when the calculation or its storage fail.
	PublishResults(eventID string, calculate ResultsCalculator) (*vote.VotingResults, error)
	// RepairResultsStage fixes the events left in results without stored results (658-AC-01): each
	// one gets its results calculated, or goes back to voting when the calculation fails.
	RepairResultsStage(calculate ResultsCalculator) ([]RepairedEvent, error)
}

// ResultsRepositories are the repositories the results calculation reads and writes. In
// PublishResults and RepairResultsStage they work inside the transaction.
type ResultsRepositories interface {
	Events() EventRepository
	Users() UserRepository
	Attachments() AttachmentRepository
	Votes() VoteRepository
	VotingConfigurations() VotingConfigurationRepository
	VotingResults() VotingResultsRepository
}

// ResultsCalculator calculates the results of an event and stores them through repos.
type ResultsCalculator func(repos ResultsRepositories, eventID string) (*vote.VotingResults, error)

// RepairedEvent is what RepairResultsStage did with one event: its results were calculated, or it
// went back to voting because Reason prevented the calculation.
type RepairedEvent struct {
	EventID      string
	BackToVoting bool
	Reason       error
}

// VoteDraftRepository defines methods for persisting partial voting selections
type VoteDraftRepository interface {
	Upsert(draft *vote.VoteDraft) error
	GetByAssignmentAndParticipant(assignmentID, participantID uuid.UUID) (*vote.VoteDraft, error)
}

// NotificationRepository persists and queries in-app notifications. Every read and update
// is scoped to the recipient and to the retention window (DEC-T08).
type NotificationRepository interface {
	CreateBatch(notifications []*notification.Notification) error
	UpsertParticipantRegistered(recipientID, eventID string) error
	ListByRecipient(recipientID string, before *time.Time, limit int) ([]*notification.Item, error)
	CountUnread(recipientID string) (int64, error)
	MarkRead(id, recipientID string) (*notification.Notification, error)
	MarkAllRead(recipientID string) (int64, error)
	DeleteExpired(recipientID string) (int64, error)
}

// VotingResultsRepository define los métodos para interactuar con resultados de votación
type VotingResultsRepository interface {
	Create(results *vote.VotingResults) error
	GetByID(id string) (*vote.VotingResults, error)
	GetByEventID(eventID string) (*vote.VotingResults, error)
	GetByEventIDs(eventIDs []string) ([]*vote.VotingResults, error)
	Update(results *vote.VotingResults) error
	Delete(eventID string) error
	GetRankingByEvent(eventID string) ([]vote.AttachmentResult, error)
}

// RepositoryContainer provides access to all repositories
type RepositoryContainer interface {
	Events() EventRepository
	Users() UserRepository
	Attachments() AttachmentRepository
	Votes() VoteRepository
	VotingConfigurations() VotingConfigurationRepository
	VotingResults() VotingResultsRepository
	Health() error
	Close() error
}

// Aquí iría la configuración de la conexión a la DB (sqlx, gorm, etc.)

// parseUUIDs parses every id, failing on the first malformed one.
func parseUUIDs(ids []string) ([]uuid.UUID, error) {
	parsed := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		u, err := uuid.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("invalid ID format %q: %w", id, err)
		}
		parsed[i] = u
	}
	return parsed, nil
}
