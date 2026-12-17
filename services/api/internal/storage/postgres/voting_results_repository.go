package postgres

import (
	"errors"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// PostgresVotingResultsRepository implements VotingResultsRepository using GORM
type PostgresVotingResultsRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresVotingResultsRepository creates a new PostgreSQL voting results repository
func NewPostgresVotingResultsRepository(db *gorm.DB) *PostgresVotingResultsRepository {
	return &PostgresVotingResultsRepository{
		db:  db,
		log: logger.Repository("voting_results"),
	}
}

func (r *PostgresVotingResultsRepository) Create(results *vote.VotingResults) error {
	r.log.Debug("creating new voting results", "results_id", results.ID, "event_id", results.EventID)

	if err := r.db.Create(results).Error; err != nil {
		r.log.Error("failed to create voting results", "error", err, "results_id", results.ID)
		return err
	}

	r.log.Info("voting results created successfully", "results_id", results.ID, "event_id", results.EventID)
	return nil
}

func (r *PostgresVotingResultsRepository) GetByEventID(eventID string) (*vote.VotingResults, error) {
	r.log.Debug("retrieving voting results by event ID", "event_id", eventID)

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, errors.New("invalid event ID format")
	}

	var results vote.VotingResults
	if err := r.db.Where("event_id = ?", eventUUID).First(&results).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("voting results not found", "event_id", eventID)
			return nil, nil // Return nil, nil instead of error when not found
		}
		r.log.Error("failed to retrieve voting results", "event_id", eventID, "error", err)
		return nil, err
	}

	r.log.Debug("voting results retrieved successfully", "event_id", eventID, "results_id", results.ID)
	return &results, nil
}

func (r *PostgresVotingResultsRepository) Update(results *vote.VotingResults) error {
	r.log.Debug("updating voting results", "results_id", results.ID)

	if err := r.db.Save(results).Error; err != nil {
		r.log.Error("failed to update voting results", "error", err, "results_id", results.ID)
		return err
	}

	r.log.Info("voting results updated successfully", "results_id", results.ID)
	return nil
}

// GetByEventIDs returns the stored results of the given events; events without results are absent.
func (r *PostgresVotingResultsRepository) GetByEventIDs(eventIDs []string) ([]*vote.VotingResults, error) {
	if len(eventIDs) == 0 {
		return []*vote.VotingResults{}, nil
	}
	ids, err := parseUUIDs(eventIDs)
	if err != nil {
		return nil, err
	}

	var results []*vote.VotingResults
	if err := r.db.Where("event_id IN ?", ids).Find(&results).Error; err != nil {
		r.log.Error("failed to retrieve voting results by event IDs", "error", err)
		return nil, err
	}
	return results, nil
}
