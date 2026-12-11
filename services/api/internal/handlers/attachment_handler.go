package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// maxAttachmentDescriptionLength bounds the optional description a participant
// can attach to their submission, to keep it a caption rather than a document.
const maxAttachmentDescriptionLength = 1000

// maxOriginalNameLength bounds the original file name of a proposal, in characters (runes) and
// without its leading and trailing spaces (INS-05, DEC-33): the name is served back in the
// Content-Disposition header of the download.
const maxOriginalNameLength = 255

// multipartFormAllowance is what an upload request may carry besides the file: the description
// (up to 1000 bytes), the file name and the multipart boundaries and headers. A request bigger
// than the maximum proposal size plus this allowance is cut without receiving the rest (INS-E10).
const multipartFormAllowance = 64 * 1024

type AttachmentHandler struct {
	attachmentRepo postgres.AttachmentRepository
	eventRepo      postgres.EventRepository
	userRepo       postgres.UserRepository
	voteRepo       postgres.VoteRepository
	fileStorage    storage.FileStorage
	config         *config.Config
	log            *log.Logger
}

func NewAttachmentHandler(attachmentRepo postgres.AttachmentRepository, eventRepo postgres.EventRepository, userRepo postgres.UserRepository, voteRepo postgres.VoteRepository, fileStorage storage.FileStorage, cfg *config.Config) *AttachmentHandler {
	return &AttachmentHandler{
		attachmentRepo: attachmentRepo,
		eventRepo:      eventRepo,
		userRepo:       userRepo,
		voteRepo:       voteRepo,
		fileStorage:    fileStorage,
		config:         cfg,
		log:            logger.Handler("attachment"),
	}
}

// neutralExtensions maps every MIME type UploadAttachment accepts to the extension used in the
// anonymous download name. Add the extension here when a new allowed type is added.
var neutralExtensions = map[string]string{
	"image/jpeg":         "jpg",
	"image/png":          "png",
	"image/gif":          "gif",
	"image/webp":         "webp",
	"application/pdf":    "pdf",
	"text/plain":         "txt",
	"application/msword": "doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
}

// neutralFilename builds the name served to evaluators. It is never derived from the original
// name or the storage filename, because both can reveal the author.
func neutralFilename(position int, mimeType string) string {
	ext, ok := neutralExtensions[mimeType]
	if !ok {
		ext = "bin"
	}
	return fmt.Sprintf("propuesta-%d.%s", position, ext)
}

// storedProposalName is the storage name of an uploaded proposal:
// {event}_{participant}_{unique id}{extension}, different on every upload (DEC-T15).
func storedProposalName(eventID, participantID, ext string) string {
	return fmt.Sprintf("%s_%s_%s%s", eventID, participantID, uuid.NewString(), ext)
}

// respondDuplicateAttachment answers INS-E15: the participant already has a proposal in the event.
func respondDuplicateAttachment(c *gin.Context, l *log.Logger, eventID, participantID, existingID string) {
	l.Warn("duplicate attachment attempt", "event_id", eventID, "participant_id", participantID, "existing_attachment", existingID)
	c.JSON(http.StatusConflict, gin.H{
		"error":                  "Participant already has an attachment for this event",
		"code":                   "DUPLICATE_ATTACHMENT",
		"existing_attachment_id": existingID,
	})
}

// respondFileTooLarge answers INS-E10. size is the size of the file or, when the upload is cut
// before receiving it, the size the request announces; it is left out when there is none.
func (h *AttachmentHandler) respondFileTooLarge(c *gin.Context, size int64) {
	h.log.Warn("file size exceeds limit", "size", size, "max_size", h.config.Upload.MaxFileSize)
	body := gin.H{
		"error":    "File size exceeds limit",
		"code":     "FILE_TOO_LARGE",
		"max_size": fmt.Sprintf("%d bytes", h.config.Upload.MaxFileSize),
	}
	if size > 0 {
		body["received_size"] = size
	}
	c.JSON(http.StatusBadRequest, body)
}

// UploadAttachment handles POST /api/events/{event_id}/participant/{participant_id}/attachment
func (h *AttachmentHandler) UploadAttachment(c *gin.Context) {
	eventID := c.Param("event_id")
	participantID := c.Param("participant_id")

	h.log.Debug("processing attachment upload", "event_id", eventID, "participant_id", participantID)

	// Validate UUID formats early. RequireSelfParticipant already refused a missing or malformed
	// participant id; a missing event id fails the parse and answers INVALID_EVENT_ID (EVE-E21).
	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		h.log.Warn("invalid event ID format", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid event ID format",
			"code":  "INVALID_EVENT_ID",
		})
		return
	}

	participantUUID, err := uuid.Parse(participantID)
	if err != nil {
		h.log.Warn("invalid participant ID format", "participant_id", participantID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid participant ID format",
			"code":  "INVALID_PARTICIPANT_ID",
		})
		return
	}

	// The event must exist and be visible to the caller before its stage is looked at: another's
	// event in creation answers like a missing one (EVE-E22, INS-E7).
	eventEntity, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		h.log.Warn("upload to a missing or hidden event", "event_id", eventID)
		return
	}

	// Validate event stage - only allow uploads during participation stage
	if eventEntity.Stage != event.StageParticipation {
		h.log.Warn("upload attempt outside participation stage", "event_id", eventID, "current_stage", eventEntity.Stage)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "File uploads are only allowed during the participation stage",
			"code":          "INVALID_EVENT_STAGE",
			"current_stage": eventEntity.Stage,
		})
		return
	}

	// Block upload if event is paused
	if eventEntity.IsPaused {
		h.log.Warn("upload attempt on paused event", "event_id", eventID)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "This event is currently paused. File uploads are not available.",
			"code":  "EVENT_PAUSED",
		})
		return
	}

	// Check if participant exists
	participant, err := h.userRepo.GetByID(participantID)
	if err != nil {
		h.log.Error("participant not found", "participant_id", participantID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Participant not found",
			"code":  "PARTICIPANT_NOT_FOUND",
		})
		return
	}

	// Prevent event creator from uploading attachments as participant
	if participant.ID == eventEntity.AuthorID {
		h.log.Warn("event creator attempted to upload attachment as participant",
			"event_id", eventID,
			"user_id", participant.ID.String())
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Event creator cannot upload attachments as a participant",
			"code":  "CREATOR_CANNOT_UPLOAD",
		})
		return
	}

	// Check if participant is registered for this event
	participantEvents, err := h.eventRepo.GetByParticipant(participantID)
	isParticipant := false
	if err == nil {
		for _, evt := range participantEvents {
			if evt.ID == eventUUID {
				isParticipant = true
				break
			}
		}
	}

	if !isParticipant {
		h.log.Warn("unauthorized upload attempt", "event_id", eventID, "participant_id", participantID)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Participant is not registered for this event",
			"code":  "NOT_REGISTERED",
		})
		return
	}

	// One proposal per participant and event (INV-13). A failed lookup must not let the upload
	// through; the unique index catches what this check cannot see (GAR-16).
	existingAttachments, err := h.attachmentRepo.GetByParticipantAndEventIDs(participantID, []string{eventID})
	if err != nil {
		h.log.Error("failed to check existing attachments", "event_id", eventID, "participant_id", participantID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to check existing attachments",
			"code":  "RETRIEVAL_ERROR",
		})
		return
	}
	if len(existingAttachments) > 0 {
		respondDuplicateAttachment(c, h.log, eventID, participantID, existingAttachments[0].ID.String())
		return
	}

	// Never receive more than the maximum proposal size plus the rest of the form (INS-E10): a
	// request that announces more is refused before reading its body, and one that does not
	// announce its size stops being read once it passes the limit.
	maxRequest := h.config.Upload.MaxFileSize + multipartFormAllowance
	if c.Request.ContentLength > maxRequest {
		h.respondFileTooLarge(c, c.Request.ContentLength)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequest)

	// Get the file from the form
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			h.respondFileTooLarge(c, c.Request.ContentLength)
			return
		}
		h.log.Warn("no file provided in request", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "No file provided",
			"code":  "NO_FILE",
		})
		return
	}
	defer file.Close()

	description := strings.TrimSpace(c.Request.FormValue("description"))
	if len(description) > maxAttachmentDescriptionLength {
		h.log.Warn("attachment description too long", "length", len(description))
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("Description cannot exceed %d characters", maxAttachmentDescriptionLength),
			"code":  "DESCRIPTION_TOO_LONG",
		})
		return
	}

	// Only the length of the name: it is not validated yet and may be very long (#742).
	h.log.Debug("file received", "filename_length", utf8.RuneCountInString(header.Filename), "size", header.Size, "content_type", header.Header.Get("Content-Type"))

	if header.Size > h.config.Upload.MaxFileSize {
		h.respondFileTooLarge(c, header.Size)
		return
	}

	// The type is recognized in the content, never taken from what the uploader declares, and it
	// must be the declared one (INS-11). An empty file has no content to recognize (INS-E20).
	declaredType := header.Header.Get("Content-Type")
	var detectedType string
	if header.Size > 0 {
		detectedType = attachment.DetectProposalType(file, header.Size)
	}
	if !attachment.IsAllowedProposalType(declaredType) || (header.Size > 0 && detectedType != declaredType) {
		h.log.Warn("file type not allowed", "declared_type", declaredType, "detected_type", detectedType)
		allowedList := make([]string, 0, len(attachment.AllowedProposalTypes))
		for _, desc := range attachment.AllowedProposalTypes {
			allowedList = append(allowedList, desc)
		}
		var detected any
		if detectedType != "" {
			detected = detectedType
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "File type not allowed",
			"code":          "INVALID_FILE_TYPE",
			"received_type": declaredType,
			"detected_type": detected,
			"allowed_types": allowedList,
		})
		return
	}
	// The recognized type is the one stored and served; an empty file keeps the declared one.
	contentType := detectedType
	if contentType == "" {
		contentType = declaredType
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		h.log.Error("failed to rewind the uploaded file", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save file to storage",
			"code":  "FILE_SAVE_ERROR",
		})
		return
	}

	// The name is stored without its leading and trailing spaces and up to 255 characters
	// (INS-05, INS-E11); it must not be a path either.
	trimmedFilename := strings.TrimSpace(header.Filename)
	cleanFilename := filepath.Base(trimmedFilename)
	if trimmedFilename == "" || utf8.RuneCountInString(trimmedFilename) > maxOriginalNameLength ||
		cleanFilename != trimmedFilename || strings.Contains(cleanFilename, "..") {
		h.log.Warn("invalid filename", "length", utf8.RuneCountInString(header.Filename))
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid filename",
			"code":  "INVALID_FILENAME",
		})
		return
	}

	// Each upload gets its own storage name (DEC-T15), so a rejected upload never overwrites or
	// deletes the file of the accepted one.
	secureFilename := storedProposalName(eventID, participantID, filepath.Ext(cleanFilename))

	// Use FileStorage interface to save the file
	ctx := context.Background()
	storageKey, err := h.fileStorage.Put(ctx, secureFilename, file, header.Size, contentType)
	if err != nil {
		h.log.Error("failed to store file", "key", secureFilename, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save file to storage",
			"code":  "FILE_SAVE_ERROR",
		})
		return
	}

	// Create attachment record
	newAttachment := attachment.NewAttachment(
		eventUUID,
		participantUUID,
		secureFilename,
		cleanFilename,
		storageKey, // Use storage key instead of file path
		contentType,
		header.Size,
		description,
	)

	if err := h.attachmentRepo.Create(newAttachment); err != nil {
		// Clean up the file: the record was not saved. Its name is unique, so this never touches
		// the file of another upload.
		if delErr := h.fileStorage.Delete(ctx, storageKey); delErr != nil {
			h.log.Error("failed to cleanup file after db error", "key", storageKey, "error", delErr)
		}
		if errors.Is(err, postgres.ErrDuplicateAttachment) {
			// Another upload of the same participant was saved first (GAR-16).
			existing, lookupErr := h.attachmentRepo.GetByParticipantAndEventIDs(participantID, []string{eventID})
			if lookupErr != nil || len(existing) == 0 {
				h.log.Error("failed to read the existing attachment after a duplicate", "event_id", eventID, "participant_id", participantID, "error", lookupErr)
				c.JSON(http.StatusInternalServerError, gin.H{
					"error": "Failed to check existing attachments",
					"code":  "RETRIEVAL_ERROR",
				})
				return
			}
			respondDuplicateAttachment(c, h.log, eventID, participantID, existing[0].ID.String())
			return
		}
		h.log.Error("failed to save attachment metadata", "attachment_id", newAttachment.ID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save attachment metadata",
			"code":  "DB_SAVE_ERROR",
		})
		return
	}

	h.log.Info("attachment uploaded successfully",
		"attachment_id", newAttachment.ID,
		"event_id", eventID,
		"participant_id", participantID,
		"filename", cleanFilename,
		"size", header.Size)

	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"id":          newAttachment.ID.String(),
			"filename":    newAttachment.OriginalName,
			"size":        newAttachment.FileSize,
			"mime_type":   newAttachment.MimeType,
			"description": newAttachment.Description,
			"participant": participant.Name,
			"uploaded_at": newAttachment.UploadedAt,
		},
		"message": "File uploaded successfully",
		"code":    "UPLOAD_SUCCESS",
	})
}

// GetAttachment handles GET /api/attachments/{attachment_id}
func (h *AttachmentHandler) GetAttachment(c *gin.Context) {
	attachmentID := c.Param("attachment_id")

	h.log.Debug("retrieving attachment", "attachment_id", attachmentID)

	attachment, err := h.attachmentRepo.GetByID(attachmentID)
	if err != nil {
		h.log.Error("attachment not found", "attachment_id", attachmentID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Attachment not found",
			"code":  "ATTACHMENT_NOT_FOUND",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"id":             attachment.ID.String(),
			"filename":       attachment.OriginalName,
			"size":           attachment.FileSize,
			"mime_type":      attachment.MimeType,
			"description":    attachment.Description,
			"vote_count":     attachment.VoteCount,
			"uploaded_at":    attachment.UploadedAt,
			"event_id":       attachment.EventID.String(),
			"participant_id": attachment.ParticipantID.String(),
		},
	})
}

// GetEventAttachments handles GET /api/events/{event_id}/attachments
func (h *AttachmentHandler) GetEventAttachments(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("retrieving event attachments", "event_id", eventID)

	userID, err := auth.GetUserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized", "code": "UNAUTHORIZED"})
		return
	}

	// A missing event and another's event in creation answer the same 404 (INS-08, EVE-E22).
	if _, err := uuid.Parse(eventID); err != nil {
		respondInvalidEventID(c)
		return
	}
	evt, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		return
	}

	// Only the event author and admins see every proposal (with authorship); anyone else
	// gets their own.
	canSeeAll := evt.AuthorID == userID
	if role, roleErr := auth.GetUserRoleFromContext(c); roleErr == nil && role == participant.RoleAdmin {
		canSeeAll = true
	}

	attachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		h.log.Error("failed to retrieve event attachments", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve attachments",
			"code":  "RETRIEVAL_ERROR",
		})
		return
	}

	if !canSeeAll {
		own := make([]*attachment.Attachment, 0, 1)
		for _, att := range attachments {
			if att.ParticipantID == userID {
				own = append(own, att)
			}
		}
		attachments = own
	}

	// Transform to response format
	attachmentData := make([]gin.H, len(attachments))
	for i, att := range attachments {
		downloadURL := fmt.Sprintf("/api/v1/attachments/%s/download", att.ID.String())
		attachmentData[i] = gin.H{
			"id":             att.ID.String(),
			"event_id":       att.EventID.String(),
			"participant_id": att.ParticipantID.String(),
			"original_name":  att.OriginalName,
			"file_size":      att.FileSize,
			"mime_type":      att.MimeType,
			"description":    att.Description,
			"uploaded_at":    att.UploadedAt,
			"url":            downloadURL,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  attachmentData,
		"count": len(attachments),
	})
}

// DownloadAttachment handles GET /api/attachments/{attachment_id}/download
func (h *AttachmentHandler) DownloadAttachment(c *gin.Context) {
	attachmentID := c.Param("attachment_id")

	h.log.Debug("downloading attachment", "attachment_id", attachmentID)

	att, err := h.attachmentRepo.GetByID(attachmentID)
	if err != nil {
		h.log.Error("attachment not found for download", "attachment_id", attachmentID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Attachment not found",
			"code":  "ATTACHMENT_NOT_FOUND",
		})
		return
	}

	filename, allowed := h.downloadName(c, att)
	if !allowed {
		h.log.Warn("unauthorized attachment download attempt", "attachment_id", attachmentID)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You are not authorized to download this attachment",
			"code":  "FORBIDDEN",
		})
		return
	}

	// Get file from storage
	ctx := context.Background()
	fileReader, err := h.fileStorage.Get(ctx, att.FilePath)
	if err != nil {
		h.log.Error("file not found in storage", "attachment_id", attachmentID, "storage_key", att.FilePath, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "File not found in storage",
			"code":  "FILE_NOT_FOUND",
		})
		return
	}
	defer fileReader.Close()

	// Always an attachment, with the escaped name and the stored allowed type, which the browser
	// must not second-guess (INS-12). Proposals stored before #648 carry the declared type, which
	// was already an allowed one (648-AC-01).
	servedType := att.MimeType
	if !attachment.IsAllowedProposalType(servedType) {
		servedType = "application/octet-stream"
	}
	c.Header("Content-Disposition", attachmentDisposition(filename))
	c.Header("Content-Type", servedType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Length", fmt.Sprintf("%d", att.FileSize))

	h.log.Info("serving file download", "attachment_id", attachmentID, "served_as", filename)

	// Stream the file to the response
	if _, err := io.Copy(c.Writer, fileReader); err != nil {
		h.log.Error("failed to stream file", "attachment_id", attachmentID, "error", err)
		return
	}
}

// DeleteAttachment handles DELETE /api/attachments/{attachment_id}
func (h *AttachmentHandler) DeleteAttachment(c *gin.Context) {
	attachmentID := c.Param("attachment_id")

	h.log.Debug("deleting attachment", "attachment_id", attachmentID)

	// Get attachment details first
	attachment, err := h.attachmentRepo.GetByID(attachmentID)
	if err != nil {
		h.log.Error("attachment not found for deletion", "attachment_id", attachmentID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Attachment not found",
			"code":  "ATTACHMENT_NOT_FOUND",
		})
		return
	}

	// Only the attachment's own owner may delete it - not the event organizer,
	// who has no business removing another participant's submission.
	userID, err := auth.GetUserIDFromContext(c)
	if err != nil || attachment.ParticipantID != userID {
		h.log.Warn("unauthorized attachment deletion attempt", "attachment_id", attachmentID)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "You are not authorized to delete this attachment",
			"code":  "FORBIDDEN",
		})
		return
	}

	// Check event stage - only allow deletion during participation stage.
	// The parent event must exist for this validation (and the creator check
	// below) to run at all - a lookup failure must not silently bypass them.
	eventEntity, err := h.eventRepo.GetByID(attachment.EventID.String())
	if err != nil {
		h.log.Error("failed to look up parent event for deletion", "attachment_id", attachmentID, "event_id", attachment.EventID.String(), "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to verify event state",
			"code":  "EVENT_LOOKUP_ERROR",
		})
		return
	}

	if eventEntity.Stage != event.StageParticipation {
		h.log.Warn("deletion attempt outside participation stage", "attachment_id", attachmentID, "event_stage", eventEntity.Stage)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Attachments can only be deleted during the participation stage",
			"code":  "INVALID_EVENT_STAGE",
		})
		return
	}

	// Prevent event creator from deleting attachments as participant
	participant, err := h.userRepo.GetByID(attachment.ParticipantID.String())
	if err == nil && participant.ID == eventEntity.AuthorID {
		h.log.Warn("event creator attempted to delete attachment as participant",
			"attachment_id", attachmentID,
			"event_id", eventEntity.ID.String(),
			"user_id", participant.ID.String())
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Event creator cannot delete attachments as a participant",
			"code":  "CREATOR_CANNOT_DELETE",
		})
		return
	}

	// Delete from database
	if err := h.attachmentRepo.Delete(attachmentID); err != nil {
		h.log.Error("failed to delete attachment from database", "attachment_id", attachmentID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to delete attachment",
			"code":  "DB_DELETE_ERROR",
		})
		return
	}

	// Delete file from storage
	ctx := context.Background()
	if err := h.fileStorage.Delete(ctx, attachment.FilePath); err != nil {
		h.log.Warn("failed to delete file from storage", "attachment_id", attachmentID, "storage_key", attachment.FilePath, "error", err)
		// Don't fail the request if file deletion fails, as DB record is already deleted
	}

	h.log.Info("attachment deleted successfully", "attachment_id", attachmentID, "filename", attachment.OriginalName)

	c.JSON(http.StatusOK, gin.H{
		"message": "Attachment deleted successfully",
		"code":    "DELETE_SUCCESS",
	})
}

// downloadName reports whether the authenticated user (set by JWTAuthMiddleware) may download
// the attachment and the file name to serve it with. Admins, the owner and the event author get
// the original name. An evaluator with the attachment in their assignment, while the event is in
// voting or results, gets a neutral name. Any lookup error denies access.
func (h *AttachmentHandler) downloadName(c *gin.Context, att *attachment.Attachment) (string, bool) {
	userID, err := auth.GetUserIDFromContext(c)
	if err != nil {
		return "", false
	}

	if role, err := auth.GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		return att.OriginalName, true
	}

	if att.ParticipantID == userID {
		return att.OriginalName, true
	}

	eventEntity, err := h.eventRepo.GetByID(att.EventID.String())
	if err != nil {
		return "", false
	}

	if eventEntity.AuthorID == userID {
		return att.OriginalName, true
	}

	if eventEntity.Stage != event.StageVoting && eventEntity.Stage != event.StageResult {
		return "", false
	}

	assignment, err := h.voteRepo.GetAssignmentByParticipant(att.EventID.String(), userID.String())
	if err != nil {
		return "", false
	}

	position, ok := assignment.PositionOf(att.ID)
	if !ok {
		return "", false
	}
	return neutralFilename(position, att.MimeType), true
}

// attachmentDisposition builds the Content-Disposition of a download (RFC 6266): always an
// attachment, with the name quoted in an ASCII form where every character that is not printable
// ASCII, a quote or a backslash becomes "_", plus the exact name in UTF-8 (RFC 8187) when the two
// differ. Nothing of the name can end the parameter or the header.
func attachmentDisposition(name string) string {
	var fallback strings.Builder
	for _, r := range name {
		if r < 0x20 || r > 0x7E || r == '"' || r == '\\' {
			fallback.WriteByte('_')
			continue
		}
		fallback.WriteRune(r)
	}
	if fallback.String() == name {
		return fmt.Sprintf(`attachment; filename="%s"`, name)
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fallback.String(), encodeRFC8187(name))
}

// encodeRFC8187 percent-encodes every byte of value that is not an attr-char of RFC 8187.
func encodeRFC8187(value string) string {
	const attrChars = "!#$&+-.^_`|~"
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		if ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9') || strings.IndexByte(attrChars, b) >= 0 {
			out.WriteByte(b)
			continue
		}
		fmt.Fprintf(&out, "%%%02X", b)
	}
	return out.String()
}
