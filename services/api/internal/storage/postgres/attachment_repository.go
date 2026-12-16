package postgres

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	attachmentDomain "github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// ErrDuplicateAttachment is returned by Create when the database rejects a second proposal of the
// same participant in the event (INV-13): it is how the second of two simultaneous uploads ends.
var ErrDuplicateAttachment = errors.New("participant already has an attachment for this event")

// UniqueAttachmentPerParticipantIndex is the unique index on attachments (event_id,
// participant_id) created by migration 029 (GAR-16).
const UniqueAttachmentPerParticipantIndex = "uq_attachments_event_participant"

// uniqueViolation is the PostgreSQL error code of a unique constraint violation.
const uniqueViolation = "23505"

// PostgresAttachmentRepository implements AttachmentRepository using GORM
type PostgresAttachmentRepository struct {
	db  *gorm.DB
	log *log.Logger
}

// NewPostgresAttachmentRepository creates a new PostgreSQL attachment repository
func NewPostgresAttachmentRepository(db *gorm.DB) *PostgresAttachmentRepository {
	return &PostgresAttachmentRepository{
		db:  db,
		log: logger.Repository("attachment"),
	}
}

func (r *PostgresAttachmentRepository) Create(attachment *attachmentDomain.Attachment) error {
	r.log.Debug("creating new attachment", "attachment_id", attachment.ID, "filename", attachment.Filename, "event_id", attachment.EventID)

	// Basic validation
	if attachment == nil {
		r.log.Error("attachment cannot be nil")
		return fmt.Errorf("attachment cannot be nil")
	}

	if attachment.Filename == "" {
		r.log.Error("attachment filename cannot be empty", "attachment_id", attachment.ID)
		return fmt.Errorf("attachment filename cannot be empty")
	}

	if attachment.OriginalName == "" {
		r.log.Error("attachment original name cannot be empty", "attachment_id", attachment.ID)
		return fmt.Errorf("attachment original name cannot be empty")
	}

	if attachment.FilePath == "" {
		r.log.Error("attachment file path cannot be empty", "attachment_id", attachment.ID)
		return fmt.Errorf("attachment file path cannot be empty")
	}

	// Validate file size (if specified)
	if attachment.FileSize < 0 {
		r.log.Error("attachment file size cannot be negative", "attachment_id", attachment.ID, "file_size", attachment.FileSize)
		return fmt.Errorf("attachment file size cannot be negative")
	}

	// Validate that event exists
	// Skip event validation for now - causing SQL issues
	// TODO: Fix event validation query
	// if attachment.EventID != uuid.Nil {
	//     var eventExists bool
	//     if err := r.db.Table("events").
	//         Select("COUNT(*) > 0").
	//         Where("id = ?", attachment.EventID).
	//         Scan(&eventExists).Error; err != nil {
	//         r.log.Error("failed to check event existence", "event_id", attachment.EventID, "error", err)
	//         return fmt.Errorf("failed to validate event existence: %w", err)
	//     }
	//     if !eventExists {
	//         r.log.Error("event does not exist", "event_id", attachment.EventID, "attachment_id", attachment.ID)
	//         return fmt.Errorf("event does not exist")
	//     }
	// }

	// Validate that participant exists
	if attachment.ParticipantID != uuid.Nil {
		var participantExists bool
		if err := r.db.Table("users").
			Select("COUNT(*) > 0").
			Where("id = ?", attachment.ParticipantID).
			Scan(&participantExists).Error; err != nil {
			r.log.Error("failed to check participant existence", "participant_id", attachment.ParticipantID, "error", err)
			return fmt.Errorf("failed to validate participant existence: %w", err)
		}

		if !participantExists {
			r.log.Error("participant does not exist", "participant_id", attachment.ParticipantID, "attachment_id", attachment.ID)
			return fmt.Errorf("participant does not exist")
		}
	}

	if err := r.db.Create(attachment).Error; err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == UniqueAttachmentPerParticipantIndex {
			r.log.Warn("participant already has a proposal in the event", "event_id", attachment.EventID, "participant_id", attachment.ParticipantID)
			return fmt.Errorf("failed to create attachment: %w", ErrDuplicateAttachment)
		}
		r.log.Error("failed to create attachment", "error", err, "attachment_id", attachment.ID)
		return fmt.Errorf("failed to create attachment: %w", err)
	}

	r.log.Info("attachment created successfully", "attachment_id", attachment.ID, "filename", attachment.Filename)
	return nil
}

func (r *PostgresAttachmentRepository) GetByID(id string) (*attachmentDomain.Attachment, error) {
	r.log.Debug("retrieving attachment by ID", "attachment_id", id)

	if id == "" {
		r.log.Error("attachment ID cannot be empty")
		return nil, errors.New("attachment ID cannot be empty")
	}

	attachmentID, err := uuid.Parse(id)
	if err != nil {
		r.log.Error("invalid attachment ID format", "attachment_id", id, "error", err)
		return nil, fmt.Errorf("invalid attachment ID format: %w", err)
	}

	var att attachmentDomain.Attachment
	if err := r.db.First(&att, attachmentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Debug("attachment not found", "attachment_id", id)
			return nil, errors.New("attachment not found")
		}
		r.log.Error("failed to retrieve attachment", "attachment_id", id, "error", err)
		return nil, fmt.Errorf("failed to retrieve attachment: %w", err)
	}

	r.log.Debug("attachment retrieved successfully", "attachment_id", id, "filename", att.Filename)
	return &att, nil
}

func (r *PostgresAttachmentRepository) GetByEventID(eventID string) ([]*attachmentDomain.Attachment, error) {
	r.log.Debug("retrieving attachments by event ID", "event_id", eventID)

	if eventID == "" {
		r.log.Error("event ID cannot be empty")
		return nil, errors.New("event ID cannot be empty")
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		r.log.Error("invalid event ID format", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("invalid event ID format: %w", err)
	}

	var attachments []*attachmentDomain.Attachment
	if err := r.db.Where("event_id = ?", eventUUID).Find(&attachments).Error; err != nil {
		r.log.Error("failed to retrieve attachments by event ID", "event_id", eventID, "error", err)
		return nil, fmt.Errorf("failed to retrieve attachments by event ID: %w", err)
	}

	r.log.Debug("attachments retrieved successfully", "event_id", eventID, "count", len(attachments))
	return attachments, nil
}

func (r *PostgresAttachmentRepository) Delete(id string) error {
	r.log.Debug("deleting attachment", "attachment_id", id)

	if id == "" {
		r.log.Error("attachment ID cannot be empty")
		return errors.New("attachment ID cannot be empty")
	}

	attachmentID, err := uuid.Parse(id)
	if err != nil {
		r.log.Error("invalid attachment ID format", "attachment_id", id, "error", err)
		return fmt.Errorf("invalid attachment ID format: %w", err)
	}

	// Start transaction for safe deletion
	tx := r.db.Begin()
	if tx.Error != nil {
		r.log.Error("failed to start transaction for attachment deletion", "attachment_id", id, "error", tx.Error)
		return fmt.Errorf("failed to start transaction: %w", tx.Error)
	}

	// Check if attachment exists before deletion
	var attachment attachmentDomain.Attachment
	if err := tx.First(&attachment, attachmentID).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			r.log.Warn("attempted to delete non-existent attachment", "attachment_id", id)
			return errors.New("attachment not found")
		}
		r.log.Error("failed to check attachment existence for deletion", "attachment_id", id, "error", err)
		return fmt.Errorf("failed to check attachment existence: %w", err)
	}

	// Check for related votes
	var voteCount int64
	if err := tx.Model(&struct{ ID uuid.UUID }{}).
		Table("votes").
		Where("attachment_id = ?", attachmentID).
		Count(&voteCount).Error; err != nil {
		tx.Rollback()
		r.log.Error("failed to check vote dependencies", "attachment_id", id, "error", err)
		return fmt.Errorf("failed to check vote dependencies: %w", err)
	}

	if voteCount > 0 {
		// Delete related votes first
		if err := tx.Where("attachment_id = ?", attachmentID).Delete(&struct{ ID uuid.UUID }{}).Error; err != nil {
			tx.Rollback()
			r.log.Error("failed to delete related votes", "attachment_id", id, "error", err)
			return fmt.Errorf("failed to delete related votes: %w", err)
		}
		r.log.Debug("deleted related votes", "attachment_id", id, "vote_count", voteCount)
	}

	// Delete the attachment
	if err := tx.Delete(&attachment).Error; err != nil {
		tx.Rollback()
		r.log.Error("failed to delete attachment", "attachment_id", id, "error", err)
		return fmt.Errorf("failed to delete attachment: %w", err)
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		r.log.Error("failed to commit attachment deletion transaction", "attachment_id", id, "error", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	r.log.Info("attachment deleted successfully", "attachment_id", id, "filename", attachment.Filename, "deleted_votes", voteCount)
	return nil
}

// GetByParticipantAndEventIDs returns the participant's attachments in any of the events.
func (r *PostgresAttachmentRepository) GetByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*attachmentDomain.Attachment, error) {
	if len(eventIDs) == 0 {
		return []*attachmentDomain.Attachment{}, nil
	}
	participantUUID, err := uuid.Parse(participantID)
	if err != nil {
		return nil, fmt.Errorf("invalid participant ID format: %w", err)
	}
	ids, err := parseUUIDs(eventIDs)
	if err != nil {
		return nil, err
	}

	var attachments []*attachmentDomain.Attachment
	if err := r.db.Where("participant_id = ? AND event_id IN ?", participantUUID, ids).Find(&attachments).Error; err != nil {
		r.log.Error("failed to retrieve attachments by participant and event IDs", "error", err)
		return nil, fmt.Errorf("failed to retrieve attachments by participant and event IDs: %w", err)
	}
	return attachments, nil
}
