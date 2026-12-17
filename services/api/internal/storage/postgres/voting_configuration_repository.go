package postgres

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// ErrVotingConfigurationNotFound is returned when an event has no voting configuration.
var ErrVotingConfigurationNotFound = errors.New("voting configuration not found")

// PostgresVotingConfigurationRepository implements VotingConfigurationRepository using GORM
type PostgresVotingConfigurationRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresVotingConfigurationRepository creates a new PostgreSQL voting configuration repository
func NewPostgresVotingConfigurationRepository(db *gorm.DB) *PostgresVotingConfigurationRepository {
	return &PostgresVotingConfigurationRepository{
		db:  db,
		log: logger.Repository("voting_configuration"),
	}
}

func (r *PostgresVotingConfigurationRepository) Create(config *vote.VotingConfiguration) error {
	r.log.Debug("creating new voting configuration", "config_id", config.ID, "event_id", config.EventID)

	// Check if configuration already exists for this event
	var existingConfig vote.VotingConfiguration
	if err := r.db.Where("event_id = ?", config.EventID).First(&existingConfig).Error; err == nil {
		r.log.Error("voting configuration already exists for event", "event_id", config.EventID, "existing_config_id", existingConfig.ID)
		return fmt.Errorf("voting configuration already exists for event %s", config.EventID.String())
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		r.log.Error("failed to check existing configuration", "event_id", config.EventID, "error", err)
		return fmt.Errorf("failed to check existing configuration: %w", err)
	}

	// Validate configuration before creating
	if err := r.ValidateConfiguration(config); err != nil {
		r.log.Error("voting configuration validation failed", "error", err, "config_id", config.ID)
		return fmt.Errorf("voting configuration validation failed: %w", err)
	}

	if err := r.db.Create(config).Error; err != nil {
		r.log.Error("failed to create voting configuration", "error", err, "config_id", config.ID)
		return fmt.Errorf("failed to create voting configuration: %w", err)
	}

	r.log.Info("voting configuration created successfully", "config_id", config.ID, "event_id", config.EventID)
	return nil
}

func (r *PostgresVotingConfigurationRepository) GetByEventID(eventID string) (*vote.VotingConfiguration, error) {
	r.log.Debug("retrieving voting configuration by event ID", "event_id", eventID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return nil, errors.New("event ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, errors.New("invalid event ID format")
	}

	var config vote.VotingConfiguration
	if err := r.db.Where("event_id = ?", eventUUID).First(&config).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("voting configuration not found", "event_id", eventID)
			return nil, ErrVotingConfigurationNotFound
		}
		r.log.Error("failed to retrieve voting configuration", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to retrieve voting configuration: %w", err)
	}

	r.log.Debug("voting configuration retrieved successfully", "event_id", eventID, "config_id", config.ID)
	return &config, nil
}

func (r *PostgresVotingConfigurationRepository) Update(config *vote.VotingConfiguration) error {
	r.log.Debug("updating voting configuration", "config_id", config.ID)

	// Validate configuration before updating
	if err := r.ValidateConfiguration(config); err != nil {
		r.log.Error("voting configuration validation failed", "error", err, "config_id", config.ID)
		return fmt.Errorf("voting configuration validation failed: %w", err)
	}

	// Check if configuration exists
	var existingConfig vote.VotingConfiguration
	if err := r.db.First(&existingConfig, config.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Error("voting configuration not found for update", "config_id", config.ID)
			return errors.New("voting configuration not found")
		}
		r.log.Error("failed to check configuration existence for update", "config_id", config.ID, "error", err)
		return fmt.Errorf("failed to check configuration existence: %w", err)
	}

	if err := r.db.Save(config).Error; err != nil {
		r.log.Error("failed to update voting configuration", "error", err, "config_id", config.ID)
		return fmt.Errorf("failed to update voting configuration: %w", err)
	}

	r.log.Info("voting configuration updated successfully", "config_id", config.ID)
	return nil
}

func (r *PostgresVotingConfigurationRepository) Delete(eventID string) error {
	r.log.Debug("deleting voting configuration", "event_id", eventID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return errors.New("event ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return errors.New("invalid event ID format")
	}

	// Check if configuration exists before deletion
	var config vote.VotingConfiguration
	if err := r.db.Where("event_id = ?", eventUUID).First(&config).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Warn("attempted to delete non-existent voting configuration", "event_id", eventID)
			return errors.New("voting configuration not found")
		}
		r.log.Error("failed to check configuration existence for deletion", "event_id", eventID, "error", err)
		return fmt.Errorf("failed to check configuration existence: %w", err)
	}

	if err := r.db.Where("event_id = ?", eventUUID).Delete(&vote.VotingConfiguration{}).Error; err != nil {
		r.log.Error("failed to delete voting configuration", "error", err, "event_id", eventID)
		return fmt.Errorf("failed to delete voting configuration: %w", err)
	}

	r.log.Info("voting configuration deleted successfully", "event_id", eventID, "config_id", config.ID)
	return nil
}

// ValidateConfiguration validates a voting configuration
func (r *PostgresVotingConfigurationRepository) ValidateConfiguration(config *vote.VotingConfiguration) error {
	if config == nil {
		return errors.New("configuration cannot be nil")
	}

	r.log.Debug("validating voting configuration", "config_id", config.ID, "event_id", config.EventID)

	if config.EventID == uuid.Nil {
		return errors.New("event ID is required")
	}

	if config.AttachmentsPerEvaluator <= 0 {
		return fmt.Errorf("attachments per evaluator must be positive, got %d", config.AttachmentsPerEvaluator)
	}

	if config.MinEvaluationsPerFile <= 0 {
		return fmt.Errorf("minimum evaluations per file must be positive, got %d", config.MinEvaluationsPerFile)
	}

	if config.AttachmentsPerEvaluator > 50 {
		return fmt.Errorf("attachments per evaluator cannot exceed 50, got %d", config.AttachmentsPerEvaluator)
	}

	if config.MinEvaluationsPerFile > 20 {
		return fmt.Errorf("minimum evaluations per file cannot exceed 20, got %d", config.MinEvaluationsPerFile)
	}

	// Validate quality thresholds
	if config.QualityGoodThreshold < 0.0 || config.QualityGoodThreshold > 1.0 {
		return fmt.Errorf("quality good threshold must be between 0.0 and 1.0, got %.2f", config.QualityGoodThreshold)
	}

	if config.QualityBadThreshold < 0.0 || config.QualityBadThreshold > 1.0 {
		return fmt.Errorf("quality bad threshold must be between 0.0 and 1.0, got %.2f", config.QualityBadThreshold)
	}

	if config.QualityGoodThreshold <= config.QualityBadThreshold {
		return fmt.Errorf("quality good threshold (%.2f) must be higher than quality bad threshold (%.2f)",
			config.QualityGoodThreshold, config.QualityBadThreshold)
	}

	// Validate adjustment magnitude
	if config.AdjustmentMagnitude < 1 || config.AdjustmentMagnitude > 10 {
		return fmt.Errorf("adjustment magnitude must be between 1 and 10, got %d", config.AdjustmentMagnitude)
	}

	if !vote.IsValidSanction(config.NonEvaluatorSanction) {
		return fmt.Errorf("non-evaluator sanction must be %q or %q, got %q",
			vote.SanctionExclusion, vote.SanctionPenalty, config.NonEvaluatorSanction)
	}
	if config.NonEvaluatorPenalty < vote.MinNonEvaluatorPenalty || config.NonEvaluatorPenalty > vote.MaxNonEvaluatorPenalty {
		return fmt.Errorf("non-evaluator penalty must be between %d and %d, got %d",
			vote.MinNonEvaluatorPenalty, vote.MaxNonEvaluatorPenalty, config.NonEvaluatorPenalty)
	}

	r.log.Debug("voting configuration validation successful", "config_id", config.ID)
	return nil
}
