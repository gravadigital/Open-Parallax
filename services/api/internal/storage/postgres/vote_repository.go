package postgres

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// PostgresVoteRepository implements VoteRepository using GORM
type PostgresVoteRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresVoteRepository creates a new PostgreSQL vote repository
func NewPostgresVoteRepository(db *gorm.DB) *PostgresVoteRepository {
	return &PostgresVoteRepository{
		db:  db,
		log: logger.Repository("vote"),
	}
}

func (r *PostgresVoteRepository) Create(vote *vote.Vote) error {
	r.log.Debug("creating new vote", "vote_id", vote.ID, "event_id", vote.EventID, "voter_id", vote.VoterID)

	// Validate vote before creating
	if err := vote.Validate(); err != nil {
		r.log.Error("vote validation failed", "error", err, "vote_id", vote.ID)
		return fmt.Errorf("vote validation failed: %w", err)
	}

	if err := r.db.Create(vote).Error; err != nil {
		r.log.Error("failed to create vote", "error", err, "vote_id", vote.ID)
		return fmt.Errorf("failed to create vote: %w", err)
	}

	r.log.Info("vote created successfully", "vote_id", vote.ID, "event_id", vote.EventID, "voter_id", vote.VoterID)
	return nil
}

func (r *PostgresVoteRepository) GetByID(id string) (*vote.Vote, error) {
	r.log.Debug("retrieving vote by ID", "vote_id", id)

	voteID, err := uuid.Parse(id)
	if err != nil {
		r.log.Error("invalid vote ID format", "vote_id", id, "error", err)
		return nil, errors.New("invalid vote ID format")
	}

	var v vote.Vote
	if err := r.db.First(&v, voteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("vote not found", "vote_id", id)
			return nil, errors.New("vote not found")
		}
		r.log.Error("failed to retrieve vote", "vote_id", id, "error", err)
		return nil, fmt.Errorf("failed to retrieve vote: %w", err)
	}

	r.log.Debug("vote retrieved successfully", "vote_id", id)
	return &v, nil
}

func (r *PostgresVoteRepository) GetByEventID(eventID string) ([]*vote.Vote, error) {
	r.log.Debug("retrieving votes by event ID", "event_id", eventID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return nil, errors.New("event ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("invalid event ID format: %w", err)
	}

	var votes []*vote.Vote
	if err := r.db.Where("event_id = ?", eventUUID).Find(&votes).Error; err != nil {
		r.log.Error("failed to retrieve votes by event ID", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to retrieve votes by event ID: %w", err)
	}

	r.log.Debug("votes retrieved successfully", "event_id", eventID, "count", len(votes))
	return votes, nil
}

func (r *PostgresVoteRepository) GetByVoterID(voterID string) ([]*vote.Vote, error) {
	r.log.Debug("retrieving votes by voter ID", "voter_id", voterID)

	if voterID == "" {
		r.log.Error("voter ID cannot be empty")
		return nil, errors.New("voter ID cannot be empty")
	}

	voterUUID, err := uuid.Parse(voterID)
	if err != nil {
		r.log.Error("invalid voter ID format", "voter_id", voterID, "error", err)
		return nil, fmt.Errorf("invalid voter ID format: %w", err)
	}

	var votes []*vote.Vote
	if err := r.db.Where("voter_id = ?", voterUUID).Find(&votes).Error; err != nil {
		r.log.Error("failed to retrieve votes by voter ID", "voter_id", voterID, "error", err)
		return nil, fmt.Errorf("failed to retrieve votes by voter ID: %w", err)
	}

	r.log.Debug("votes retrieved successfully", "voter_id", voterID, "count", len(votes))
	return votes, nil
}

// Assignment methods

func (r *PostgresVoteRepository) CreateAssignment(assignment *vote.Assignment) error {
	r.log.Debug("creating new assignment", "assignment_id", assignment.ID, "event_id", assignment.EventID, "participant_id", assignment.ParticipantID)

	// Validate assignment before creating
	if assignment.EventID == uuid.Nil {
		r.log.Error("event ID cannot be nil", "assignment_id", assignment.ID)
		return errors.New("event ID is required")
	}

	if assignment.ParticipantID == uuid.Nil {
		r.log.Error("participant ID cannot be nil", "assignment_id", assignment.ID)
		return errors.New("participant ID is required")
	}

	if err := r.db.Create(assignment).Error; err != nil {
		r.log.Error("failed to create assignment", "error", err, "assignment_id", assignment.ID)
		return fmt.Errorf("failed to create assignment: %w", err)
	}

	r.log.Info("assignment created successfully", "assignment_id", assignment.ID, "event_id", assignment.EventID, "participant_id", assignment.ParticipantID)
	return nil
}

func (r *PostgresVoteRepository) GetAssignmentsByEventID(eventID string) ([]*vote.Assignment, error) {
	r.log.Debug("retrieving assignments by event ID", "event_id", eventID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return nil, errors.New("event ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("invalid event ID format: %w", err)
	}

	var assignments []*vote.Assignment
	if err := r.db.Where("event_id = ?", eventUUID).Find(&assignments).Error; err != nil {
		r.log.Error("failed to retrieve assignments by event ID", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to retrieve assignments by event ID: %w", err)
	}

	r.log.Debug("assignments retrieved successfully", "event_id", eventID, "count", len(assignments))
	return assignments, nil
}

func (r *PostgresVoteRepository) GetAssignmentByParticipant(eventID, participantID string) (*vote.Assignment, error) {
	r.log.Debug("retrieving assignment by participant", "event_id", eventID, "participant_id", participantID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return nil, errors.New("event ID cannot be empty")
	}

	if participantID == "" {
		r.log.Error("participant ID cannot be empty")
		return nil, errors.New("participant ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("invalid event ID format: %w", err)
	}

	participantUUID, err := uuid.Parse(participantID)
	if err != nil {
		r.log.Error("invalid participant ID format", "participant_id", participantID, "error", err)
		return nil, fmt.Errorf("invalid participant ID format: %w", err)
	}

	var assignment vote.Assignment
	if err := r.db.Where("event_id = ? AND participant_id = ?", eventUUID, participantUUID).First(&assignment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("assignment not found", "event_id", eventID, "participant_id", participantID)
			return nil, ErrAssignmentNotFound
		}
		r.log.Error("failed to retrieve assignment by participant", "event_id", eventID, "participant_id", participantID, "error", err)
		return nil, fmt.Errorf("failed to retrieve assignment by participant: %w", err)
	}

	r.log.Debug("assignment retrieved successfully", "event_id", eventID, "participant_id", participantID, "assignment_id", assignment.ID)
	return &assignment, nil
}

func (r *PostgresVoteRepository) UpdateAssignment(assignment *vote.Assignment) error {
	r.log.Debug("updating assignment", "assignment_id", assignment.ID)

	// Validate assignment before updating
	if assignment.EventID == uuid.Nil {
		r.log.Error("event ID cannot be nil", "assignment_id", assignment.ID)
		return errors.New("event ID is required")
	}

	if assignment.ParticipantID == uuid.Nil {
		r.log.Error("participant ID cannot be nil", "assignment_id", assignment.ID)
		return errors.New("participant ID is required")
	}

	// Check if assignment exists
	var existingAssignment vote.Assignment
	if err := r.db.First(&existingAssignment, assignment.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Error("assignment not found for update", "assignment_id", assignment.ID)
			return errors.New("assignment not found")
		}
		r.log.Error("failed to check assignment existence for update", "assignment_id", assignment.ID, "error", err)
		return fmt.Errorf("failed to check assignment existence: %w", err)
	}

	if err := r.db.Save(assignment).Error; err != nil {
		r.log.Error("failed to update assignment", "error", err, "assignment_id", assignment.ID)
		return fmt.Errorf("failed to update assignment: %w", err)
	}

	r.log.Info("assignment updated successfully", "assignment_id", assignment.ID)
	return nil
}

// ErrAssignmentNotFound is returned when a participant has no assignment in the event.
var ErrAssignmentNotFound = errors.New("assignment not found")

// ReplaceAssignmentVotes deletes the assignment's votes and inserts the new ones in a single
// transaction. Completion flags and vote counts are maintained by DB triggers (DEC-T01).
//
// The event row is locked first, shared (GAR-23): the publication locks it exclusively (GAR-17), so
// a ranking being stored when the author publishes is stored before the calculation, and one that
// arrives while the event is published waits for it and is refused with a *NotInVotingError
// instead of being stored after the results. Rankings of different evaluators do not wait for
// each other. Then the assignment row is locked, so two submissions of the same ranking run one
// after the other: the second replaces the first instead of adding its votes next to them (GAR-08).
// Last, the rows of the proposals whose vote counters change are locked in id order, so rankings
// of different evaluators that share proposals never deadlock on those counters.
func (r *PostgresVoteRepository) ReplaceAssignmentVotes(assignmentID string, votes []*vote.Vote) (bool, error) {
	id, err := uuid.Parse(assignmentID)
	if err != nil {
		return false, fmt.Errorf("replace votes: invalid assignment id: %w", err)
	}

	replaced := false
	err = r.db.Transaction(func(tx *gorm.DB) error {
		// The event of an assignment never changes, so it is read before taking any lock.
		var eventIDs []uuid.UUID
		if err := tx.Raw("SELECT event_id FROM assignments WHERE id = ?", id).Scan(&eventIDs).Error; err != nil {
			return fmt.Errorf("replace votes: read assignment: %w", err)
		}
		if len(eventIDs) == 0 {
			return ErrAssignmentNotFound
		}
		var stages []string
		if err := tx.Raw("SELECT stage FROM events WHERE id = ? FOR SHARE", eventIDs[0]).Scan(&stages).Error; err != nil {
			return fmt.Errorf("replace votes: lock event: %w", err)
		}
		if len(stages) == 0 {
			return fmt.Errorf("replace votes: lock event: %w", gorm.ErrRecordNotFound)
		}
		if stage := event.Stage(stages[0]); stage != event.StageVoting {
			return &NotInVotingError{Stage: stage}
		}

		var locked int64
		lock := tx.Raw("SELECT 1 FROM assignments WHERE id = ? FOR UPDATE", id).Scan(&locked)
		if lock.Error != nil {
			return fmt.Errorf("replace votes: lock assignment: %w", lock.Error)
		}
		if lock.RowsAffected == 0 {
			return ErrAssignmentNotFound
		}

		// Every vote deleted or inserted updates its proposal's vote counter (GAR-14), which locks
		// the proposal's row. Rankings of different evaluators share proposals in any order, so the
		// rows of every proposal this replacement touches (the previous votes' and the new ones')
		// are locked here first, all in id order: two submissions then wait for each other instead
		// of each holding a proposal the other needs (a deadlock, which aborts one of them).
		newProposals := make([]uuid.UUID, 0, len(votes))
		for _, v := range votes {
			newProposals = append(newProposals, v.AttachmentID)
		}
		var proposals []uuid.UUID
		if err := tx.Raw(`SELECT id FROM attachments
			WHERE id IN (SELECT attachment_id FROM votes WHERE assignment_id = ?) OR id IN ?
			ORDER BY id FOR NO KEY UPDATE`, id, newProposals).Scan(&proposals).Error; err != nil {
			return fmt.Errorf("replace votes: lock proposals: %w", err)
		}

		res := tx.Where("assignment_id = ?", id).Delete(&vote.Vote{})
		if res.Error != nil {
			return fmt.Errorf("replace votes: delete previous: %w", res.Error)
		}
		replaced = res.RowsAffected > 0

		for _, v := range votes {
			if err := v.Validate(); err != nil {
				return fmt.Errorf("replace votes: validate: %w", err)
			}
			if err := tx.Create(v).Error; err != nil {
				return fmt.Errorf("replace votes: insert: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		if !errors.Is(err, ErrNotInVoting) {
			r.log.Error("failed to replace assignment votes", "assignment_id", assignmentID, "error", err)
		}
		return false, err
	}
	return replaced, nil
}

// GetAssignmentsByParticipantAndEventIDs returns the participant's assignments in any of the events.
func (r *PostgresVoteRepository) GetAssignmentsByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*vote.Assignment, error) {
	if len(eventIDs) == 0 {
		return []*vote.Assignment{}, nil
	}
	participantUUID, err := uuid.Parse(participantID)
	if err != nil {
		return nil, fmt.Errorf("invalid participant ID format: %w", err)
	}
	ids, err := parseUUIDs(eventIDs)
	if err != nil {
		return nil, err
	}

	var assignments []*vote.Assignment
	if err := r.db.Where("participant_id = ? AND event_id IN ?", participantUUID, ids).Find(&assignments).Error; err != nil {
		r.log.Error("failed to retrieve assignments by participant and event IDs", "error", err)
		return nil, fmt.Errorf("failed to retrieve assignments by participant and event IDs: %w", err)
	}
	return assignments, nil
}
