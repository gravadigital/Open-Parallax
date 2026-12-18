package postgres

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
)

// ErrNotInVoting means the event was no longer in the voting stage when its row was locked: another
// request published it first.
var ErrNotInVoting = errors.New("the event is not in the voting stage")

// NotInVotingError is ErrNotInVoting with the stage the event was found in once its row was locked,
// for a caller that answers it (VOT-E10).
type NotInVotingError struct{ Stage event.Stage }

func (e *NotInVotingError) Error() string {
	return fmt.Sprintf("%s (current: %s)", ErrNotInVoting, e.Stage)
}

func (e *NotInVotingError) Unwrap() error { return ErrNotInVoting }

// PostgresVotingSetupRepository implements VotingSetupRepository using GORM
type PostgresVotingSetupRepository struct {
	db *gorm.DB
}

// NewPostgresVotingSetupRepository creates a new PostgreSQL voting setup repository
func NewPostgresVotingSetupRepository(db *gorm.DB) VotingSetupRepository {
	return &PostgresVotingSetupRepository{db: db}
}

// OpenVoting moves the event to voting, stores the configuration (replacing one
// created earlier through the deprecated endpoint) and inserts the assignments.
// The configuration goes before the assignments because the assignment trigger
// reads it. The event row is locked first, so opening the voting waits for a registration in
// progress and a registration that comes after it finds the event in voting (GAR-25).
func (r *PostgresVotingSetupRepository) OpenVoting(eventID string, estimatedDate *time.Time, config *vote.VotingConfiguration, assignments []*vote.Assignment) error {
	id, err := uuid.Parse(eventID)
	if err != nil {
		return fmt.Errorf("open voting: invalid event id: %w", err)
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		txc := NewTransactionContainer(tx)

		if _, err := lockEventStage(tx, id); err != nil {
			return fmt.Errorf("open voting: %w", err)
		}

		if err := txc.Events().UpdateStageWithEstimatedDate(eventID, event.StageVoting, estimatedDate); err != nil {
			return fmt.Errorf("open voting: update stage: %w", err)
		}

		existing, err := txc.VotingConfigurations().GetByEventID(eventID)
		switch {
		case err == nil:
			config.ID = existing.ID
			config.CreatedAt = existing.CreatedAt
			if err := txc.VotingConfigurations().Update(config); err != nil {
				return fmt.Errorf("open voting: replace configuration: %w", err)
			}
		case errors.Is(err, ErrVotingConfigurationNotFound):
			if err := txc.VotingConfigurations().Create(config); err != nil {
				return fmt.Errorf("open voting: create configuration: %w", err)
			}
		default:
			return fmt.Errorf("open voting: load configuration: %w", err)
		}

		for _, a := range assignments {
			if err := txc.Votes().CreateAssignment(a); err != nil {
				return fmt.Errorf("open voting: create assignment: %w", err)
			}
		}
		return nil
	})
}

// lockEventStage locks the event row until the transaction ends and returns its stage.
func lockEventStage(tx *gorm.DB, eventID uuid.UUID) (event.Stage, error) {
	var stage string
	err := tx.Raw("SELECT stage FROM events WHERE id = ? FOR UPDATE", eventID).Row().Scan(&stage)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("lock event: %w", gorm.ErrRecordNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("lock event: %w", err)
	}
	return event.Stage(stage), nil
}

// PublishResults moves the event to results and runs calculate in the same transaction (GAR-17).
// The event row is locked first, so two publications of the same event run one after the other:
// the second finds it in results and gets ErrNotInVoting. Any failure rolls back the stage too.
func (r *PostgresVotingSetupRepository) PublishResults(eventID string, calculate ResultsCalculator) (*vote.VotingResults, error) {
	id, err := uuid.Parse(eventID)
	if err != nil {
		return nil, fmt.Errorf("publish results: invalid event id: %w", err)
	}

	var results *vote.VotingResults
	err = r.db.Transaction(func(tx *gorm.DB) error {
		stage, err := lockEventStage(tx, id)
		if err != nil {
			return fmt.Errorf("publish results: %w", err)
		}
		if stage != event.StageVoting {
			return ErrNotInVoting
		}

		txc := NewTransactionContainer(tx)
		if err := txc.Events().UpdateStage(eventID, event.StageResult); err != nil {
			return fmt.Errorf("publish results: update stage: %w", err)
		}
		// Inside the transaction the event is already in results, which the calculation requires
		// (GAR-15); nobody else sees it there until the commit.
		results, err = calculate(txc, eventID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

// RepairResultsStage repairs, one transaction per event, the events in results without a stored
// results record (658-AC-01). The calculation runs inside a savepoint: when it fails, its writes
// are undone and the event goes back to voting, keeping its estimated voting end date. Nobody is
// notified. An event that another process repaired meanwhile is skipped.
func (r *PostgresVotingSetupRepository) RepairResultsStage(calculate ResultsCalculator) ([]RepairedEvent, error) {
	var ids []uuid.UUID
	if err := r.db.Raw(`SELECT e.id FROM events e
		WHERE e.stage = ? AND NOT EXISTS (SELECT 1 FROM voting_results vr WHERE vr.event_id = e.id)
		ORDER BY e.id`, event.StageResult).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("repair results stage: list events: %w", err)
	}

	var repaired []RepairedEvent
	for _, id := range ids {
		var outcome *RepairedEvent
		err := r.db.Transaction(func(tx *gorm.DB) error {
			stage, err := lockEventStage(tx, id)
			if err != nil {
				return err
			}
			var stored int64
			if err := tx.Raw("SELECT COUNT(*) FROM voting_results WHERE event_id = ?", id).Scan(&stored).Error; err != nil {
				return fmt.Errorf("count results: %w", err)
			}
			if stage != event.StageResult || stored > 0 {
				return nil
			}

			calcErr := tx.Transaction(func(sp *gorm.DB) error {
				_, err := calculate(NewTransactionContainer(sp), id.String())
				return err
			})
			if calcErr == nil {
				outcome = &RepairedEvent{EventID: id.String()}
				return nil
			}
			if err := NewTransactionContainer(tx).Events().UpdateStage(id.String(), event.StageVoting); err != nil {
				return fmt.Errorf("back to voting: %w", err)
			}
			outcome = &RepairedEvent{EventID: id.String(), BackToVoting: true, Reason: calcErr}
			return nil
		})
		if err != nil {
			return repaired, fmt.Errorf("repair results stage: event %s: %w", id, err)
		}
		if outcome != nil {
			repaired = append(repaired, *outcome)
		}
	}
	return repaired, nil
}
