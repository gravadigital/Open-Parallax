package postgres

import (
	"errors"
	"fmt"
	"math/rand"
	"time"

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

		var locked vote.Assignment
		lock := tx.Raw("SELECT * FROM assignments WHERE id = ? FOR UPDATE", id).Scan(&locked)
		if lock.Error != nil {
			return fmt.Errorf("replace votes: lock assignment: %w", lock.Error)
		}
		if lock.RowsAffected == 0 {
			return ErrAssignmentNotFound
		}

		// The handler validated the ranking against the assignment before this lock; a conflict of
		// interest declared since then may have taken a proposal out of it (GAR-29). Checked again
		// here, every vote must still be on an assigned proposal.
		if !allAssigned(locked.GetAttachmentUUIDs(), votes) {
			return ErrRankingNotAssignment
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
		if !errors.Is(err, ErrNotInVoting) && !errors.Is(err, ErrRankingNotAssignment) {
			r.log.Error("failed to replace assignment votes", "assignment_id", assignmentID, "error", err)
		}
		return false, err
	}
	return replaced, nil
}

// allAssigned reports whether every vote is on a proposal of the assignment. The handler already
// checked that the ranking is the whole assignment (VOT-E11); what can change after that check is
// only the assignment, when a conflict of interest takes a proposal out of it (GAR-29).
func allAssigned(assigned []uuid.UUID, votes []*vote.Vote) bool {
	in := make(map[uuid.UUID]bool, len(assigned))
	for _, id := range assigned {
		in[id] = true
	}
	for _, v := range votes {
		if !in[v.AttachmentID] {
			return false
		}
	}
	return true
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

// ErrRankingNotAssignment means a ranking no longer matches its assignment: a conflict of interest
// declared while it was being sent changed the assignment (VOT-E11, GAR-29).
var ErrRankingNotAssignment = errors.New("the ranking does not match the assignment")

// ConflictOutcome is what a declared conflict of interest left: the assignment as it is now, the
// proposal that took the conflicted one's place (nil if none) and the evaluator's conflicts.
type ConflictOutcome struct {
	Assignment  *vote.Assignment
	Replacement *uuid.UUID
	Declared    int
	Limit       int
}

// DeclareConflict records the evaluator's conflict of interest with a proposal of their assignment
// and replaces it (VOT-15, VOT-16) in a single transaction (GAR-29):
//
//  1. The event row is locked shared and the stage checked again, as when sending the ranking
//     (GAR-23): a declaration arriving while the author publishes waits and is refused with a
//     *NotInVotingError, so none is stored once the event is in results.
//  2. A lock per event for the conflicts (pg_advisory_xact_lock) makes two declarations of the
//     same event choose their replacements one after the other, each with the counts the other
//     left.
//  3. The assignment row is locked, so a declaration and a ranking of the same evaluator never
//     mix: whichever comes second sees the first (a completed assignment refuses the declaration;
//     a ranking built before the declaration is refused with ErrRankingNotAssignment).
//
// Then the rules of vote.PlanConflict decide, and the conflict row is inserted before the
// assignment changes, so the triggers of migration 037 check both (GAR-02, GAR-28). The draft, if
// any, follows the assignment (VOT-16).
func (r *PostgresVoteRepository) DeclareConflict(eventID, participantID, attachmentID uuid.UUID, reason string) (*ConflictOutcome, error) {
	var outcome *ConflictOutcome
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var stages []string
		if err := tx.Raw("SELECT stage FROM events WHERE id = ? FOR SHARE", eventID).Scan(&stages).Error; err != nil {
			return fmt.Errorf("declare conflict: lock event: %w", err)
		}
		if len(stages) == 0 {
			return fmt.Errorf("declare conflict: lock event: %w", gorm.ErrRecordNotFound)
		}
		if stage := event.Stage(stages[0]); stage != event.StageVoting {
			return &NotInVotingError{Stage: stage}
		}

		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "conflicts:"+eventID.String()).Error; err != nil {
			return fmt.Errorf("declare conflict: lock conflicts: %w", err)
		}

		var assignment vote.Assignment
		res := tx.Raw("SELECT * FROM assignments WHERE event_id = ? AND participant_id = ? FOR UPDATE", eventID, participantID).Scan(&assignment)
		if res.Error != nil {
			return fmt.Errorf("declare conflict: lock assignment: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrAssignmentNotFound
		}

		var m int
		cfg := tx.Raw("SELECT attachments_per_evaluator FROM voting_configurations WHERE event_id = ?", eventID).Scan(&m)
		if cfg.Error != nil {
			return fmt.Errorf("declare conflict: read configuration: %w", cfg.Error)
		}
		if cfg.RowsAffected == 0 {
			return fmt.Errorf("declare conflict: read configuration: %w", gorm.ErrRecordNotFound)
		}

		var declared []uuid.UUID
		if err := tx.Raw("SELECT attachment_id FROM conflict_declarations WHERE assignment_id = ?", assignment.ID).Scan(&declared).Error; err != nil {
			return fmt.Errorf("declare conflict: read conflicts: %w", err)
		}

		var own []uuid.UUID
		if err := tx.Raw("SELECT id FROM attachments WHERE event_id = ? AND participant_id = ?", eventID, participantID).Scan(&own).Error; err != nil {
			return fmt.Errorf("declare conflict: read own proposal: %w", err)
		}

		// Every proposal of the voting (its author is an evaluator), with how many assignments
		// include it now.
		var counts []struct {
			ID         uuid.UUID
			Evaluators int
		}
		if err := tx.Raw(`SELECT a.id, (SELECT COUNT(*) FROM assignments s WHERE s.event_id = a.event_id AND a.id = ANY(s.attachment_ids)) AS evaluators
			FROM attachments a
			WHERE a.event_id = ? AND EXISTS (SELECT 1 FROM assignments o WHERE o.event_id = a.event_id AND o.participant_id = a.participant_id)`,
			eventID).Scan(&counts).Error; err != nil {
			return fmt.Errorf("declare conflict: count evaluators: %w", err)
		}

		in := vote.ConflictInput{
			Assigned:   assignment.GetAttachmentUUIDs(),
			Completed:  assignment.IsCompleted,
			M:          m,
			Declared:   declared,
			Evaluators: make(map[uuid.UUID]int, len(counts)),
			Conflicted: attachmentID,
		}
		if len(own) > 0 {
			in.Own = own[0]
		}
		for _, c := range counts {
			in.Evaluators[c.ID] = c.Evaluators
		}
		plan, err := vote.PlanConflict(in, rand.New(rand.NewSource(time.Now().UnixNano())))
		if err != nil {
			return err
		}

		if err := tx.Create(&vote.ConflictDeclaration{
			EventID:                 eventID,
			AssignmentID:            assignment.ID,
			ParticipantID:           participantID,
			AttachmentID:            attachmentID,
			Reason:                  reason,
			ReplacementAttachmentID: plan.Replacement,
			DeclaredAt:              time.Now(),
		}).Error; err != nil {
			return fmt.Errorf("declare conflict: insert: %w", err)
		}

		// A vote left on the conflicted proposal (only a partial ranking from before rankings had to
		// be complete could leave one) would point outside the assignment.
		if err := tx.Exec("DELETE FROM votes WHERE assignment_id = ? AND attachment_id = ?", assignment.ID, attachmentID).Error; err != nil {
			return fmt.Errorf("declare conflict: delete votes: %w", err)
		}

		assignment.AttachmentIDs = vote.ToStringArray(plan.Assigned)
		if err := tx.Exec("UPDATE assignments SET attachment_ids = ?::uuid[], updated_at = CURRENT_TIMESTAMP WHERE id = ?",
			assignment.AttachmentIDs, assignment.ID).Error; err != nil {
			return fmt.Errorf("declare conflict: update assignment: %w", err)
		}

		var draft vote.VoteDraft
		found := tx.Raw("SELECT * FROM vote_drafts WHERE assignment_id = ? AND participant_id = ? FOR UPDATE", assignment.ID, participantID).Scan(&draft)
		if found.Error != nil {
			return fmt.Errorf("declare conflict: read draft: %w", found.Error)
		}
		if found.RowsAffected > 0 {
			rankings := vote.DraftAfterConflict(draft.Rankings, attachmentID, plan.Replacement)
			if err := tx.Model(&vote.VoteDraft{}).Where("id = ?", draft.ID).
				Updates(map[string]any{"rankings": rankings, "updated_at": time.Now()}).Error; err != nil {
				return fmt.Errorf("declare conflict: update draft: %w", err)
			}
		}

		outcome = &ConflictOutcome{
			Assignment:  &assignment,
			Replacement: plan.Replacement,
			Declared:    len(declared) + 1,
			Limit:       vote.ConflictLimit(m),
		}
		return nil
	})
	if err != nil {
		var notInVoting *NotInVotingError
		if !errors.As(err, &notInVoting) && !errors.Is(err, ErrAssignmentNotFound) && !isConflictRule(err) {
			r.log.Error("failed to declare conflict of interest", "event_id", eventID, "participant_id", participantID, "error", err)
		}
		return nil, err
	}
	return outcome, nil
}

func isConflictRule(err error) bool {
	return errors.Is(err, vote.ErrConflictLimitReached) || errors.Is(err, vote.ErrRankingAlreadySubmitted) ||
		errors.Is(err, vote.ErrConflictNotAssigned) || errors.Is(err, vote.ErrConflictNotAllowed)
}

// GetConflictsByEventID returns every conflict of interest declared in the event.
func (r *PostgresVoteRepository) GetConflictsByEventID(eventID string) ([]*vote.ConflictDeclaration, error) {
	id, err := uuid.Parse(eventID)
	if err != nil {
		return nil, fmt.Errorf("invalid event ID format: %w", err)
	}
	var out []*vote.ConflictDeclaration
	if err := r.db.Where("event_id = ?", id).Order("declared_at").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("failed to retrieve conflicts: %w", err)
	}
	return out, nil
}

// CountConflictsByAssignment returns how many conflicts of interest the assignment's evaluator
// declared.
func (r *PostgresVoteRepository) CountConflictsByAssignment(assignmentID uuid.UUID) (int, error) {
	var n int64
	if err := r.db.Model(&vote.ConflictDeclaration{}).Where("assignment_id = ?", assignmentID).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("failed to count conflicts: %w", err)
	}
	return int(n), nil
}
