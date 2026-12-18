package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/notification"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

type DistributedVoteHandler struct {
	voteRepo       postgres.VoteRepository
	eventRepo      postgres.EventRepository
	attachmentRepo postgres.AttachmentRepository
	userRepo       postgres.UserRepository
	configRepo     postgres.VotingConfigurationRepository
	resultsRepo    postgres.VotingResultsRepository
	votingService  *vote.VotingService
	// notifier emits in-app notifications, best effort (DEC-T08); may be nil.
	notifier *notification.Service
	config   *config.Config
	log      *log.Logger
}

// notify emits in-app notifications; a failure is logged and never reaches the response.
func (h *DistributedVoteHandler) notify(eventID uuid.UUID, t notification.Type, recipients []uuid.UUID, dataFor func(uuid.UUID) notification.Data) {
	if h.notifier == nil {
		return
	}
	if err := h.notifier.Send(eventID, t, recipients, dataFor); err != nil {
		h.log.Warn("failed to create notifications", "event_id", eventID, "type", t, "error", err)
	}
}

func NewDistributedVoteHandler(
	voteRepo postgres.VoteRepository,
	eventRepo postgres.EventRepository,
	attachmentRepo postgres.AttachmentRepository,
	userRepo postgres.UserRepository,
	configRepo postgres.VotingConfigurationRepository,
	resultsRepo postgres.VotingResultsRepository,
	cfg *config.Config,
	notifier *notification.Service,
) *DistributedVoteHandler {
	// Create adapters to bridge interface differences
	voteAdapter := NewVoteRepositoryAdapter(voteRepo)
	attachmentAdapter := NewAttachmentRepositoryAdapter(attachmentRepo)
	userAdapter := NewUserRepositoryAdapter(userRepo)

	votingService := vote.NewVotingService(voteAdapter, attachmentAdapter, userAdapter)

	return &DistributedVoteHandler{
		voteRepo:       voteRepo,
		eventRepo:      eventRepo,
		attachmentRepo: attachmentRepo,
		userRepo:       userRepo,
		configRepo:     configRepo,
		resultsRepo:    resultsRepo,
		votingService:  votingService,
		notifier:       notifier,
		config:         cfg,
		log:            logger.Handler("distributed_vote"),
	}
}

// minProposalsToVote is the number of proposals (and therefore evaluators)
// needed to open the voting stage.
const minProposalsToVote = 3

// VotingConfigRequest is the voting configuration the organizer sends. Optional
// fields are pointers so that an omitted value takes the default and an explicit
// zero is respected.
type VotingConfigRequest struct {
	AttachmentsPerEvaluator int `json:"attachments_per_evaluator" binding:"required,min=1,max=50"`
	// QualityLevel is flexible, balanced or strict; omitted or null, balanced (VOT-02). It is
	// raw so that a value that is not a string is rejected as a level (VOT-E3), not as a payload.
	QualityLevel *json.RawMessage `json:"quality_level"`
	// The quality thresholds are no longer chosen: a request that brings one, whatever its
	// value and null included, is rejected (VOT-E3, DEC-61).
	QualityGoodThreshold  presentField `json:"quality_good_threshold"`
	QualityBadThreshold   presentField `json:"quality_bad_threshold"`
	AdjustmentMagnitude   *int         `json:"adjustment_magnitude" binding:"omitempty,min=1,max=10"`
	MinEvaluationsPerFile *int         `json:"min_evaluations_per_file" binding:"omitempty,min=1,max=20"`
	// NonEvaluatorSanction is "exclusion" (default) or "penalty"; NonEvaluatorPenalty is the
	// number of places the proposal drops under "penalty". Both are checked by
	// vote.BuildVotingConfiguration.
	NonEvaluatorSanction *string `json:"non_evaluator_sanction"`
	NonEvaluatorPenalty  *int    `json:"non_evaluator_penalty"`
}

// presentField records only whether its key was in the JSON object, whatever its value: unlike a
// pointer, encoding/json calls UnmarshalJSON on a non-pointer field also for a null.
type presentField struct{ Present bool }

func (p *presentField) UnmarshalJSON([]byte) error {
	p.Present = true
	return nil
}

func (r VotingConfigRequest) input() vote.ConfigInput {
	var level *string
	if r.QualityLevel != nil {
		var name string
		if err := json.Unmarshal(*r.QualityLevel, &name); err != nil {
			// Not a string: kept as its JSON text, which is no level (VOT-E3).
			name = string(*r.QualityLevel)
		}
		level = &name
	}
	return vote.ConfigInput{
		AttachmentsPerEvaluator: r.AttachmentsPerEvaluator,
		QualityLevel:            level,
		QualityThresholdsSent:   r.QualityGoodThreshold.Present || r.QualityBadThreshold.Present,
		AdjustmentMagnitude:     r.AdjustmentMagnitude,
		MinEvaluationsPerFile:   r.MinEvaluationsPerFile,
		NonEvaluatorSanction:    r.NonEvaluatorSanction,
		NonEvaluatorPenalty:     r.NonEvaluatorPenalty,
	}
}

// qualityLevels returns the thresholds of each quality level in this deploy (DEC-63). A
// configuration that was never loaded (only in tests) has none, and takes the defaults.
func qualityLevels(cfg *config.Config) vote.QualityLevels {
	if cfg == nil || cfg.Quality.Levels == (vote.QualityLevels{}) {
		return vote.DefaultQualityLevels()
	}
	return cfg.Quality.Levels
}

// sanctionOrDefault reports the sanction a configuration applies: one stored before the
// sanction existed has none, and the engine treats it as exclusion.
func sanctionOrDefault(s string) string {
	if s == "" {
		return vote.SanctionExclusion
	}
	return s
}

func respondInsufficientProposals(c *gin.Context, count int) {
	c.JSON(http.StatusBadRequest, gin.H{
		"error":            "At least 3 participants with a proposal are required for voting",
		"code":             "INSUFFICIENT_ATTACHMENTS",
		"current_count":    count,
		"required_minimum": minProposalsToVote,
	})
}

// CreateVotingConfiguration handles POST /api/events/{event_id}/voting-config
func (h *DistributedVoteHandler) CreateVotingConfiguration(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("creating voting configuration", "event_id", eventID)

	// Validate required parameters
	if eventID == "" {
		h.log.Warn("missing event_id parameter")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "event_id is required",
			"code":  "MISSING_EVENT_ID",
		})
		return
	}

	// Validate UUID format
	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		h.log.Warn("invalid event_id format", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid event_id format",
			"code":  "INVALID_EVENT_ID",
		})
		return
	}

	// Authorization handled by RequireEventOwner middleware (author or admin)
	// User is guaranteed to have permission to configure this event

	var req VotingConfigRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid request payload", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": err.Error(),
		})
		return
	}

	// Check if event exists
	eventObj, err := h.eventRepo.GetByID(eventID)
	if err != nil {
		h.log.Error("event not found", "event_id", eventID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Event not found",
			"code":  "EVENT_NOT_FOUND",
		})
		return
	}

	// Authorization handled by RequireEventOwner middleware (author or admin)
	// User is guaranteed to have permission to configure this event

	// Only allow configuration during participation or voting stages
	// (after participants have uploaded files but before results are calculated)
	if eventObj.Stage != event.StageParticipation && eventObj.Stage != event.StageVoting {
		h.log.Warn("voting configuration attempt in wrong stage", "event_id", eventID, "current_stage", eventObj.Stage)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Voting configuration can only be set during participation or voting stages",
			"code":          "INVALID_EVENT_STAGE",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	// Check if configuration already exists
	existingConfig, err := h.configRepo.GetByEventID(eventID)
	if err == nil && existingConfig != nil {
		h.log.Warn("voting configuration already exists", "event_id", eventID, "existing_config_id", existingConfig.ID)
		c.JSON(http.StatusConflict, gin.H{
			"error": "Voting configuration already exists for this event",
			"code":  "CONFIG_EXISTS",
			"existing_config": gin.H{
				"id":         existingConfig.ID.String(),
				"created_at": existingConfig.CreatedAt,
			},
		})
		return
	}

	// Participants are only counted for the statistics; evaluators are the
	// owners of the proposals.
	participants, err := h.userRepo.GetEventParticipants(eventID)
	if err != nil {
		h.log.Error("failed to get participants", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get participants",
			"code":  "PARTICIPANTS_ERROR",
		})
		return
	}

	attachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		h.log.Error("failed to get attachments", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get attachments",
			"code":  "ATTACHMENTS_ERROR",
		})
		return
	}

	if len(attachments) < minProposalsToVote {
		h.log.Warn("insufficient proposals for voting", "event_id", eventID, "attachment_count", len(attachments))
		respondInsufficientProposals(c, len(attachments))
		return
	}

	config, err := vote.BuildVotingConfiguration(eventUUID, req.input(), len(attachments), qualityLevels(h.config))
	if err != nil {
		h.log.Warn("invalid voting configuration", "event_id", eventID, "error", err)
		respondVotingConfigError(c, err)
		return
	}
	config.CreatedAt = time.Now()

	maxPossibleAssignments := config.AttachmentsPerEvaluator * len(attachments)
	minRequiredAssignments := config.MinEvaluationsPerFile * len(attachments)

	// Save configuration
	if err := h.configRepo.Create(config); err != nil {
		h.log.Error("failed to save voting configuration", "event_id", eventID, "config_id", config.ID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to save voting configuration",
			"code":  "DB_SAVE_ERROR",
		})
		return
	}

	h.log.Info("voting configuration created successfully",
		"event_id", eventID,
		"config_id", config.ID,
		"participants", len(participants),
		"attachments", len(attachments))

	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"id":                        config.ID.String(),
			"event_id":                  eventID,
			"attachments_per_evaluator": config.AttachmentsPerEvaluator,
			"quality_level":             config.QualityLevel,
			"quality_good_threshold":    config.QualityGoodThreshold,
			"quality_bad_threshold":     config.QualityBadThreshold,
			"adjustment_magnitude":      config.AdjustmentMagnitude,
			"min_evaluations_per_file":  config.MinEvaluationsPerFile,
			"non_evaluator_sanction":    sanctionOrDefault(config.NonEvaluatorSanction),
			"non_evaluator_penalty":     config.NonEvaluatorPenalty,
			"created_at":                config.CreatedAt,
		},
		"message": "Voting configuration created successfully",
		"code":    "CONFIG_CREATED",
		"statistics": gin.H{
			"participants_count": len(participants),
			"attachments_count":  len(attachments),
			"max_evaluations":    maxPossibleAssignments,
			"min_evaluations":    minRequiredAssignments,
		},
	})
}

// GenerateAssignments handles POST /api/events/{event_id}/generate-assignments
func (h *DistributedVoteHandler) GenerateAssignments(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("generating assignments", "event_id", eventID)

	// Validate required parameters
	if eventID == "" {
		h.log.Warn("missing event_id parameter")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "event_id is required",
			"code":  "MISSING_EVENT_ID",
		})
		return
	}

	// Validate UUID format
	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		h.log.Warn("invalid event_id format", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid event_id format",
			"code":  "INVALID_EVENT_ID",
		})
		return
	}

	// Authorization handled by RequireEventOwner middleware (author or admin)
	// User is guaranteed to have permission to generate assignments

	// Check if event exists and is in voting stage
	eventObj, err := h.eventRepo.GetByID(eventID)
	if err != nil {
		h.log.Error("event not found", "event_id", eventID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Event not found",
			"code":  "EVENT_NOT_FOUND",
		})
		return
	}

	if eventObj.Stage != event.StageVoting {
		h.log.Warn("assignment generation attempt in wrong stage", "event_id", eventID, "current_stage", eventObj.Stage)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Assignments can only be generated during voting stage",
			"code":          "INVALID_EVENT_STAGE",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	// Check if assignments already exist
	existingAssignments, err := h.voteRepo.GetAssignmentsByEventID(eventID)
	if err == nil && len(existingAssignments) > 0 {
		h.log.Warn("assignments already exist", "event_id", eventID, "existing_count", len(existingAssignments))
		c.JSON(http.StatusConflict, gin.H{
			"error":                "Assignments already exist for this event",
			"code":                 "ASSIGNMENTS_EXIST",
			"existing_assignments": len(existingAssignments),
		})
		return
	}

	attachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		h.log.Error("failed to get attachments", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get attachments",
			"code":  "ATTACHMENTS_ERROR",
		})
		return
	}

	if len(attachments) < minProposalsToVote {
		h.log.Warn("insufficient proposals for assignment generation", "event_id", eventID, "attachment_count", len(attachments))
		respondInsufficientProposals(c, len(attachments))
		return
	}

	// Evaluators are the participants who uploaded a proposal.
	participants := make([]uuid.UUID, len(attachments))
	attachmentIDs := make([]uuid.UUID, len(attachments))
	for i, a := range attachments {
		participants[i] = a.ParticipantID
		attachmentIDs[i] = a.ID
	}

	// Get voting configuration
	config, err := h.configRepo.GetByEventID(eventID)
	if err != nil {
		h.log.Error("voting configuration not found", "event_id", eventID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Voting configuration not found for this event",
			"code":    "CONFIG_NOT_FOUND",
			"details": "Please create a voting configuration before generating assignments",
		})
		return
	}

	// Validate configuration is still valid with current data
	if err := h.votingService.ValidateVotingConfiguration(config, len(attachments), len(participants)); err != nil {
		h.log.Error("voting configuration is no longer valid", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Voting configuration is no longer valid with current data",
			"code":    "CONFIG_INVALID",
			"details": err.Error(),
		})
		return
	}

	// Generate assignments
	h.log.Info("generating assignments",
		"event_id", eventID,
		"participants", len(participants),
		"attachments", len(attachmentIDs))

	assignments, err := h.votingService.GenerateAssignments(eventUUID, participants, attachmentIDs, config)
	if err != nil {
		h.log.Error("failed to generate assignments", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate assignments",
			"code":  "GENERATION_FAILED",
		})
		return
	}

	// Save assignments to database
	savedCount := 0
	for _, assignment := range assignments {
		if err := h.voteRepo.CreateAssignment(assignment); err != nil {
			h.log.Error("failed to save assignment",
				"event_id", eventID,
				"assignment_id", assignment.ID,
				"participant_id", assignment.ParticipantID,
				"error", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to save assignment",
				"code":  "DB_SAVE_ERROR",
			})
			return
		}
		savedCount++
	}

	h.log.Info("assignments generated and saved successfully",
		"event_id", eventID,
		"assignments_count", savedCount,
		"participants", len(participants),
		"attachments", len(attachmentIDs))

	// Calculate assignment statistics
	totalEvaluations := 0
	for _, assignment := range assignments {
		totalEvaluations += len(assignment.GetAttachmentUUIDs())
	}

	c.JSON(http.StatusCreated, gin.H{
		"data": gin.H{
			"assignments_count":         len(assignments),
			"total_participants":        len(participants),
			"total_attachments":         len(attachmentIDs),
			"total_evaluations":         totalEvaluations,
			"attachments_per_evaluator": config.AttachmentsPerEvaluator,
		},
		"message": "Assignments generated successfully",
		"code":    "ASSIGNMENTS_GENERATED",
		"config": gin.H{
			"id":                        config.ID.String(),
			"attachments_per_evaluator": config.AttachmentsPerEvaluator,
			"min_evaluations_per_file":  config.MinEvaluationsPerFile,
		},
	})
}

// GetParticipantAssignment handles GET /api/events/{event_id}/participants/{participant_id}/assignment
func (h *DistributedVoteHandler) GetParticipantAssignment(c *gin.Context) {
	eventID := c.Param("event_id")
	participantID := c.Param("participant_id")

	// The identifiers' format comes before anything else (EVE-E21); RequireWellFormedIDs already
	// refused them on the route.
	if !wellFormedParticipantPath(c, eventID, participantID) {
		return
	}

	// The event must exist and be visible before its stage is looked at: another's event in
	// creation answers like a missing one (EVE-E22, VOT-E7).
	eventObj, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		return
	}

	// Assignments are readable while voting and, read-only, in results
	if eventObj.Stage != event.StageVoting && eventObj.Stage != event.StageResult {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Assignments are only available during voting and results stages",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	// Check if participant is registered for this event
	participantEvents, err := h.eventRepo.GetByParticipant(participantID)
	isParticipant := false
	if err == nil {
		for _, evt := range participantEvents {
			if evt.ID.String() == eventID {
				isParticipant = true
				break
			}
		}
	}

	if !isParticipant {
		c.JSON(http.StatusForbidden, gin.H{"error": "Participant is not registered for this event"})
		return
	}

	// Get assignment for this participant
	assignment, err := h.voteRepo.GetAssignmentByParticipant(eventID, participantID)
	if err != nil {
		if errors.Is(err, postgres.ErrAssignmentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Participant has no assignment in this event",
				"code":  "NO_ASSIGNMENT",
			})
			return
		}
		h.log.Error("failed to retrieve assignment", "error", err, "event_id", eventID, "participant_id", participantID)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve assignment",
			"code":  "RETRIEVAL_ERROR",
		})
		return
	}

	payload, ok := h.anonymousAssignment(c, eventID, assignment)
	if !ok {
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"assignment":     payload,
		"event_name":     eventObj.Name,
		"participant_id": participantID,
	})
}

// anonymousAssignment builds the evaluator's view of their assignment: each proposal as
// «Propuesta N», with type, size and description and never its author (anonymous evaluation),
// plus how many conflicts of interest they declared and may declare (VOT-06). It answers the
// failure itself and returns false when something cannot be read.
func (h *DistributedVoteHandler) anonymousAssignment(c *gin.Context, eventID string, assignment *vote.Assignment) (gin.H, bool) {
	fail := func(msg string, args ...any) (gin.H, bool) {
		h.log.Error(msg, args...)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve assignment",
			"code":  "RETRIEVAL_ERROR",
		})
		return nil, false
	}

	eventAttachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		return fail("failed to retrieve event attachments", "error", err, "event_id", eventID)
	}
	attachmentsByID := make(map[uuid.UUID]*attachment.Attachment, len(eventAttachments))
	for _, att := range eventAttachments {
		attachmentsByID[att.ID] = att
	}

	// The payload is built explicitly: it must never carry authorship (anonymous evaluation).
	items := make([]gin.H, 0, len(assignment.AttachmentIDs))
	for _, attachmentID := range assignment.GetAttachmentUUIDs() {
		att, ok := attachmentsByID[attachmentID]
		if !ok {
			return fail("assigned attachment not found in event",
				"event_id", eventID, "assignment_id", assignment.ID, "attachment_id", attachmentID)
		}
		position, _ := assignment.PositionOf(attachmentID)
		var description any
		if att.Description != "" {
			description = att.Description
		}
		items = append(items, gin.H{
			"id":          att.ID.String(),
			"label":       fmt.Sprintf("Propuesta %d", position),
			"mime_type":   att.MimeType,
			"file_size":   att.FileSize,
			"description": description,
		})
	}

	declared, err := h.voteRepo.CountConflictsByAssignment(assignment.ID)
	if err != nil {
		return fail("failed to count conflicts of interest", "error", err, "assignment_id", assignment.ID)
	}
	config, err := h.configRepo.GetByEventID(eventID)
	if err != nil {
		return fail("failed to read voting configuration", "error", err, "event_id", eventID)
	}

	return gin.H{
		"id":                 assignment.ID.String(),
		"event_id":           assignment.EventID.String(),
		"is_completed":       assignment.IsCompleted,
		"completed_at":       assignment.CompletedAt,
		"attachments":        items,
		"conflicts_declared": declared,
		"conflict_limit":     vote.ConflictLimit(config.AttachmentsPerEvaluator),
	}, true
}

// SubmitRankingVotes handles POST /api/events/{event_id}/participants/{participant_id}/ranking-votes
func (h *DistributedVoteHandler) SubmitRankingVotes(c *gin.Context) {
	eventID := c.Param("event_id")
	participantID := c.Param("participant_id")

	// The identifiers' format comes before anything else (EVE-E21); RequireWellFormedIDs already
	// refused them on the route.
	if !wellFormedParticipantPath(c, eventID, participantID) {
		return
	}

	var req struct {
		AssignmentID string `json:"assignment_id" binding:"required"`
		Rankings     []struct {
			AttachmentID string `json:"attachment_id" binding:"required"`
			Rank         int    `json:"rank" binding:"required,min=1"`
		} `json:"rankings" binding:"required,dive"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"details": err.Error(),
		})
		return
	}

	// The event must exist and be visible before its stage is looked at: another's event in
	// creation answers like a missing one (EVE-E22, VOT-E10).
	eventObj, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		return
	}

	if eventObj.Stage != event.StageVoting {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Voting is only allowed during voting stage",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	// Check if participant is registered
	participantEvents, err := h.eventRepo.GetByParticipant(participantID)
	isParticipant := false
	if err == nil {
		for _, evt := range participantEvents {
			if evt.ID.String() == eventID {
				isParticipant = true
				break
			}
		}
	}

	if !isParticipant {
		c.JSON(http.StatusForbidden, gin.H{"error": "Participant is not registered for this event"})
		return
	}

	eventUUID := uuid.MustParse(eventID)
	participantUUID := uuid.MustParse(participantID)
	assignmentUUID, err := uuid.Parse(req.AssignmentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid assignment_id format"})
		return
	}

	// Verify assignment belongs to participant and event
	assignment, err := h.voteRepo.GetAssignmentByParticipant(eventID, participantID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Assignment not found for this participant"})
		return
	}

	if assignment.ID != assignmentUUID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Assignment ID does not match participant's assignment"})
		return
	}

	// Get assigned attachments to validate the vote
	assignedAttachments := assignment.GetAttachmentUUIDs()
	assignedMap := make(map[uuid.UUID]bool)
	for _, attachmentID := range assignedAttachments {
		assignedMap[attachmentID] = true
	}

	// The ranking must be a permutation of the whole assignment: every assigned proposal exactly
	// once. A partial list, or one that repeats a proposal, would let an evaluator leave a
	// competitor unranked or give another two votes (Merrifield & Saari 2009: each evaluator
	// ranks all m proposals they received).
	if len(req.Rankings) != len(assignedAttachments) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":    "The ranking must include every assigned proposal exactly once",
			"expected": len(assignedAttachments),
			"received": len(req.Rankings),
		})
		return
	}
	// Compared as parsed UUIDs, so the same id in another letter case still counts as a repeat.
	// Together with the length check and the assignment check below, this makes the ranking a
	// permutation of the assignment.
	seenAttachments := make(map[uuid.UUID]bool, len(req.Rankings))
	for _, ranking := range req.Rankings {
		attachmentUUID, err := uuid.Parse(ranking.AttachmentID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Invalid attachment_id format: " + ranking.AttachmentID,
			})
			return
		}
		if seenAttachments[attachmentUUID] {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Duplicate attachment in ranking: " + ranking.AttachmentID,
			})
			return
		}
		seenAttachments[attachmentUUID] = true
	}

	// Validate rankings (should be consecutive integers starting from 1)
	rankSet := make(map[int]bool)
	for _, ranking := range req.Rankings {
		if rankSet[ranking.Rank] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Duplicate rank found"})
			return
		}
		rankSet[ranking.Rank] = true
	}

	// Check that ranks form a complete sequence
	for i := 1; i <= len(req.Rankings); i++ {
		if !rankSet[i] {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Rankings must be consecutive integers starting from 1",
			})
			return
		}
	}

	// Create vote records
	var votes []*vote.Vote
	for _, ranking := range req.Rankings {
		attachmentUUID, err := uuid.Parse(ranking.AttachmentID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Invalid attachment_id format: " + ranking.AttachmentID,
			})
			return
		}

		// Check if attachment is in participant's assignment
		if !assignedMap[attachmentUUID] {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Attachment is not assigned to this participant: " + ranking.AttachmentID,
			})
			return
		}

		// Check if attachment exists and belongs to this event
		attachment, err := h.attachmentRepo.GetByID(ranking.AttachmentID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Attachment not found: " + ranking.AttachmentID,
			})
			return
		}

		if attachment.EventID != eventUUID {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Attachment does not belong to this event: " + ranking.AttachmentID,
			})
			return
		}

		vote := &vote.Vote{
			ID:           uuid.New(),
			EventID:      eventUUID,
			AssignmentID: assignmentUUID,
			VoterID:      participantUUID,
			AttachmentID: attachmentUUID,
			RankPosition: ranking.Rank,
		}
		votes = append(votes, vote)
	}

	// Replace the previous ranking (if any) atomically; triggers keep is_completed and vote_count.
	replaced, err := h.voteRepo.ReplaceAssignmentVotes(assignment.ID.String(), votes)
	// The stage is checked again with the event row locked: the author may have published the
	// results since it was read above, and then the ranking is refused, not stored late (GAR-23).
	var closed *postgres.NotInVotingError
	if errors.As(err, &closed) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Voting is only allowed during voting stage",
			"current_stage": closed.Stage.String(),
		})
		return
	}
	// A conflict of interest declared while the ranking was being sent changed the assignment: the
	// ranking includes a proposal no longer assigned (VOT-E11, GAR-29).
	if errors.Is(err, postgres.ErrRankingNotAssignment) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "The ranking includes a proposal that is no longer assigned to this participant",
		})
		return
	}
	if err != nil {
		h.log.Error("failed to save ranking votes",
			"error", err,
			"event_id", eventID,
			"participant_id", participantID,
			"assignment_id", assignment.ID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save votes"})
		return
	}

	h.notify(eventUUID, notification.TypeRankingSubmitted, []uuid.UUID{participantUUID}, func(uuid.UUID) notification.Data {
		return notification.Data{"replaced": replaced}
	})

	c.JSON(http.StatusCreated, gin.H{
		"message":        "Ranking votes submitted successfully",
		"event_id":       eventID,
		"participant_id": participantID,
		"votes_count":    len(votes),
		"replaced":       replaced,
	})
}

// DeclareConflict handles POST /api/v1/events/{event_id}/participants/{participant_id}/conflicts:
// the evaluator declares a conflict of interest with a proposal of their assignment, and it is
// replaced at once (VOT-15, VOT-16, DEC-48 to DEC-51). Only the evaluator themselves, during voting
// and before sending their ranking (DEC-49); the transaction and its locks are GAR-29's.
func (h *DistributedVoteHandler) DeclareConflict(c *gin.Context) {
	eventID := c.Param("event_id")
	participantID := c.Param("participant_id")

	// The identifiers' format comes before anything else (EVE-E21); RequireWellFormedIDs already
	// refused them on the route.
	if !wellFormedParticipantPath(c, eventID, participantID) {
		return
	}

	var req struct {
		AttachmentID string `json:"attachment_id" binding:"required"`
		Reason       string `json:"reason" binding:"required"`
	}
	invalid := func(details string) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request payload", "code": "INVALID_PAYLOAD", "details": details})
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		invalid(err.Error())
		return
	}
	attachmentUUID, err := uuid.Parse(req.AttachmentID)
	if err != nil {
		invalid("attachment_id must be a UUID")
		return
	}
	if !vote.IsValidConflictReason(req.Reason) {
		invalid(fmt.Sprintf("reason must be %q or %q", vote.ConflictReasonInstitutional, vote.ConflictReasonPersonal))
		return
	}

	// The event must exist and be visible before its stage is looked at (EVE-E22).
	eventObj, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		return
	}
	respondStage := func(stage event.Stage) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "Conflicts of interest can only be declared during the voting stage",
			"code":          "INVALID_EVENT_STAGE",
			"current_stage": stage.String(),
		})
	}
	if eventObj.Stage != event.StageVoting {
		respondStage(eventObj.Stage)
		return
	}

	participantEvents, err := h.eventRepo.GetByParticipant(participantID)
	isParticipant := false
	if err == nil {
		for _, evt := range participantEvents {
			if evt.ID.String() == eventID {
				isParticipant = true
				break
			}
		}
	}
	if !isParticipant {
		c.JSON(http.StatusForbidden, gin.H{"error": "Participant is not registered for this event"})
		return
	}

	outcome, err := h.voteRepo.DeclareConflict(uuid.MustParse(eventID), uuid.MustParse(participantID), attachmentUUID, req.Reason)
	var closed *postgres.NotInVotingError
	switch {
	case errors.As(err, &closed):
		// Checked again with the event row locked: the author may have published meanwhile.
		respondStage(closed.Stage)
		return
	case errors.Is(err, postgres.ErrAssignmentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Participant has no assignment in this event", "code": "NO_ASSIGNMENT"})
		return
	case errors.Is(err, vote.ErrRankingAlreadySubmitted):
		c.JSON(http.StatusConflict, gin.H{"error": "The ranking was already submitted: no conflict can be declared", "code": "RANKING_ALREADY_SUBMITTED"})
		return
	case errors.Is(err, vote.ErrConflictLimitReached):
		body := gin.H{"error": "Every conflict of interest the event allows was already declared", "code": "CONFLICT_LIMIT_REACHED"}
		if config, cfgErr := h.configRepo.GetByEventID(eventID); cfgErr == nil {
			body["limit"] = vote.ConflictLimit(config.AttachmentsPerEvaluator)
		}
		c.JSON(http.StatusConflict, body)
		return
	case errors.Is(err, vote.ErrConflictNotAssigned):
		c.JSON(http.StatusBadRequest, gin.H{"error": "The proposal is not in the participant's assignment", "code": "ATTACHMENT_NOT_ASSIGNED"})
		return
	case errors.Is(err, vote.ErrConflictNotAllowed):
		c.JSON(http.StatusConflict, gin.H{"error": "There is no proposal to replace it with", "code": "CONFLICT_NOT_ALLOWED"})
		return
	case err != nil:
		h.log.Error("failed to declare conflict of interest", "error", err, "event_id", eventID, "participant_id", participantID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to declare the conflict of interest", "code": "CONFLICT_SAVE_ERROR"})
		return
	}

	payload, ok := h.anonymousAssignment(c, eventID, outcome.Assignment)
	if !ok {
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"assignment":         payload,
		"replaced":           outcome.Replacement != nil,
		"conflicts_declared": outcome.Declared,
		"conflict_limit":     outcome.Limit,
	})
}

// handlerRepositories exposes the handler's own repositories, outside any transaction, as the
// repositories of the results calculation.
type handlerRepositories struct{ h *DistributedVoteHandler }

func (r handlerRepositories) Events() postgres.EventRepository           { return r.h.eventRepo }
func (r handlerRepositories) Users() postgres.UserRepository             { return r.h.userRepo }
func (r handlerRepositories) Attachments() postgres.AttachmentRepository { return r.h.attachmentRepo }
func (r handlerRepositories) Votes() postgres.VoteRepository             { return r.h.voteRepo }
func (r handlerRepositories) VotingConfigurations() postgres.VotingConfigurationRepository {
	return r.h.configRepo
}
func (r handlerRepositories) VotingResults() postgres.VotingResultsRepository { return r.h.resultsRepo }

// repositories returns the handler's own repositories as ResultsRepositories.
func (h *DistributedVoteHandler) repositories() postgres.ResultsRepositories {
	return handlerRepositories{h: h}
}

// calculateAndStore computes the MBC ranking reading through repos, fills in participant names and
// upserts the row in voting_results through repos. The names are stored together with the ranking,
// so read-only consumers can serve them straight from the table.
func calculateAndStore(repos postgres.ResultsRepositories, eventID string, eventUUID uuid.UUID, config *vote.VotingConfiguration) (*vote.VotingResults, error) {
	votingService := vote.NewVotingService(
		NewVoteRepositoryAdapter(repos.Votes()),
		NewAttachmentRepositoryAdapter(repos.Attachments()),
		NewUserRepositoryAdapter(repos.Users()),
	)
	results, err := votingService.CalculateModifiedBordaCount(eventUUID, config)
	if err != nil {
		return nil, err
	}

	// Populate participant names for each attachment
	participantNames := make(map[string]string)
	for i := range results.GlobalRanking {
		participantID := results.GlobalRanking[i].ParticipantID.String()

		if name, found := participantNames[participantID]; found {
			results.GlobalRanking[i].ParticipantName = name
		} else {
			participant, err := repos.Users().GetByID(participantID)
			if err == nil && participant != nil {
				participantNames[participantID] = participant.Name
				results.GlobalRanking[i].ParticipantName = participant.Name
			}
		}
	}

	for i := range results.AdjustedRanking {
		participantID := results.AdjustedRanking[i].ParticipantID.String()
		if name, found := participantNames[participantID]; found {
			results.AdjustedRanking[i].ParticipantName = name
		}
	}

	// Upsert: results are replaced when they are recalculated (RES-06)
	existingResults, err := repos.VotingResults().GetByEventID(eventID)
	if err != nil || existingResults == nil {
		if err := repos.VotingResults().Create(results); err != nil {
			return nil, fmt.Errorf("failed to save results: %w", err)
		}
	} else {
		results.ID = existingResults.ID
		if err := repos.VotingResults().Update(results); err != nil {
			return nil, fmt.Errorf("failed to update results: %w", err)
		}
	}

	return results, nil
}

// CalculateAndStoreResults calculates and stores the ranking of an event through repos; it is the
// postgres.ResultsCalculator that runs inside the transaction that publishes the results (GAR-17)
// and inside the repair of the events left in results without them (658-AC-01), so anonymous
// visitors can read the stored results without triggering a recalculation. It returns
// vote.ErrNoCompletedRankings when no evaluator completed their ranking (DEC-12).
func (h *DistributedVoteHandler) CalculateAndStoreResults(repos postgres.ResultsRepositories, eventID string) (*vote.VotingResults, error) {
	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		return nil, fmt.Errorf("invalid event_id format: %w", err)
	}

	eventObj, err := repos.Events().GetByID(eventID)
	if err != nil {
		return nil, fmt.Errorf("event not found: %w", err)
	}
	// The consensus must stay hidden while people are still ranking (Merrifield & Saari 2009):
	// an evaluator who could read G would copy it and get Q≈1.
	if eventObj.Stage != event.StageResult {
		return nil, fmt.Errorf("results can only be calculated in the results stage (current: %s)", eventObj.Stage.String())
	}

	config, err := repos.VotingConfigurations().GetByEventID(eventID)
	if err != nil {
		return nil, fmt.Errorf("voting configuration not found: %w", err)
	}

	return calculateAndStore(repos, eventID, eventUUID, config)
}

// GetStoredResults handles GET /api/events/{event_id}/distributed-results
// Read-only counterpart of GetDistributedResults: it returns the ranking that
// was stored when the event entered the results stage and never recalculates,
// which is what makes it safe to expose without authentication. Nothing is
// served before the results stage, so voters cannot see the consensus.
func (h *DistributedVoteHandler) GetStoredResults(c *gin.Context) {
	eventID := c.Param("event_id")
	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_id is required"})
		return
	}
	if _, err := uuid.Parse(eventID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event_id format"})
		return
	}

	// Another's event in creation answers like a missing one, never with its stage (EVE-E22,
	// RES-E1).
	eventObj, ok := visibleEvent(c, h.eventRepo, eventID)
	if !ok {
		return
	}
	if eventObj.Stage != event.StageResult {
		c.JSON(http.StatusForbidden, gin.H{
			"error":         "Results can only be viewed in the results stage",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	results, err := h.resultsRepo.GetByEventID(eventID)
	if err != nil || results == nil {
		// Nothing stored yet: the event entered the results stage before this
		// calculation existed, or a recalculate is still pending.
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "RESULTS_NOT_CALCULATED",
			"message": "Results have not been calculated yet for this event",
		})
		return
	}

	// Every participant's Q is left out: each evaluator's quality score is not public. The
	// adjustment of each proposal (how many places and why), and whether it was excluded for not
	// evaluating, reveal how its author evaluated: the event's author and admins see them all with
	// G; anyone else gets only the proposals with a position in G′, sees the detail only of their
	// own proposal, and of the proposals without position only their own (RES-05, DEC-29, DEC-30).
	seeAll, viewer := resultsDetailFor(c, eventObj)
	resultData := gin.H{
		"id":                        results.ID.String(),
		"event_id":                  results.EventID.String(),
		"total_participants":        results.TotalParticipants,
		"attachments_per_evaluator": results.AttachmentsPerEvaluator,
		"calculated_at":             results.CalculatedAt,
		"updated_at":                results.UpdatedAt,
	}
	// The total of evaluations minus the votes of the ranked proposals gives the votes the
	// proposals without position received, which tells an excluded one apart (DEC-29).
	if seeAll {
		resultData["total_votes"] = results.TotalVotes
		resultData["global_ranking"] = results.GlobalRanking
		resultData["adjusted_ranking"] = results.AdjustedRanking
	} else {
		resultData["adjusted_ranking"] = publicRanking(results.AdjustedRanking, viewer)
	}

	if c.Query("include_metrics") == "true" {
		if config, err := h.configRepo.GetByEventID(eventID); err == nil && config != nil {
			resultData["configuration"] = config
		}
	}

	c.JSON(http.StatusOK, gin.H{"data": resultData})
}

// GetDistributedResults handles POST /api/events/{event_id}/distributed-results/recalculate.
// The route only lets the event author and admins in (RES-06), and the handler only works in
// the results stage.
func (h *DistributedVoteHandler) GetDistributedResults(c *gin.Context) {
	eventID := c.Param("event_id")
	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_id is required"})
		return
	}

	eventUUID, err := uuid.Parse(eventID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event_id format"})
		return
	}

	// Check if event exists
	eventObj, err := h.eventRepo.GetByID(eventID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
		return
	}

	// Check if event is in voting or results stage
	if eventObj.Stage != event.StageResult {
		c.JSON(http.StatusForbidden, gin.H{
			"error":         "Results can only be viewed in the results stage",
			"current_stage": eventObj.Stage.String(),
		})
		return
	}

	// Get voting configuration
	config, err := h.configRepo.GetByEventID(eventID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Voting configuration not found",
			"details": "Please create a voting configuration before calculating results",
		})
		return
	}

	// Calculate Modified Borda Count results, fill participant names and upsert
	results, err := calculateAndStore(h.repositories(), eventID, eventUUID, config)
	if err != nil {
		h.log.Error("failed to calculate or save voting results", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to calculate results",
		})
		return
	}

	// Get additional metrics
	includeMetrics := c.Query("include_metrics") == "true"

	// Build complete response matching VotingResults structure
	resultData := gin.H{
		"id":                        results.ID.String(),
		"event_id":                  results.EventID.String(),
		"global_ranking":            results.GlobalRanking,
		"adjusted_ranking":          results.AdjustedRanking,
		"participant_qualities":     results.ParticipantQualities,
		"total_participants":        results.TotalParticipants,
		"total_votes":               results.TotalVotes,
		"attachments_per_evaluator": results.AttachmentsPerEvaluator,
		"calculated_at":             results.CalculatedAt,
		"updated_at":                results.UpdatedAt,
	}

	if includeMetrics {
		resultData["configuration"] = config
	}

	// Wrap in {data: ...} structure for frontend consistency
	c.JSON(http.StatusOK, gin.H{
		"data": resultData,
	})
}

// GetVotingStatistics handles GET /api/events/{event_id}/voting-statistics
func (h *DistributedVoteHandler) GetVotingStatistics(c *gin.Context) {
	eventID := c.Param("event_id")
	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_id is required"})
		return
	}

	// A missing event and another's event in creation answer the same 404 (VOT-10, EVE-E22); a
	// malformed id is refused as such (EVE-E21).
	if _, err := uuid.Parse(eventID); err != nil {
		respondInvalidEventID(c)
		return
	}
	// The route lets in only the event's author and the admins (VOT-10, DEC-29); RequireEventOwner
	// does not look the event up for an admin, so a missing or hidden one is still answered here.
	if _, ok := visibleEvent(c, h.eventRepo, eventID); !ok {
		return
	}

	// Get basic voting statistics
	votes, err := h.voteRepo.GetByEventID(eventID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get votes"})
		return
	}

	// Get assignments to calculate accurate completion statistics
	assignments, err := h.voteRepo.GetAssignmentsByEventID(eventID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get assignments"})
		return
	}

	// Calculate comprehensive statistics
	totalVotes := len(votes)
	participantVotes := make(map[uuid.UUID]int)
	attachmentVotes := make(map[uuid.UUID]int)

	for _, vote := range votes {
		participantVotes[vote.VoterID]++
		attachmentVotes[vote.AttachmentID]++
	}

	// Count completed assignments. The progress never reports the quality of the evaluators: Q is
	// not published (VOT-10, DEC-04); the author or an admin sees it on recalculation (RES-06).
	totalAssignments := len(assignments)
	completedAssignments := 0
	for _, assignment := range assignments {
		if assignment.IsCompleted {
			completedAssignments++
		}
	}

	completionRate := 0.0
	if totalAssignments > 0 {
		completionRate = float64(completedAssignments) / float64(totalAssignments)
	}

	// The conflicts of interest declared, per proposal and reason, never who declared them
	// (VOT-17, DEC-52): the route is the author's and the admins' only.
	conflicts, err := h.voteRepo.GetConflictsByEventID(eventID)
	if err != nil {
		h.log.Error("failed to get conflicts of interest", "error", err, "event_id", eventID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get conflicts"})
		return
	}

	// Wrap response in {data: ...} for frontend consistency
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"event_id":                  eventID,
			"total_votes":               totalVotes,
			"total_assignments":         totalAssignments,
			"completed_assignments":     completedAssignments,
			"completion_rate":           completionRate,
			"attachments_with_votes":    len(attachmentVotes),
			"unique_voters":             len(participantVotes),
			"participant_voting_status": participantVotingStatus(assignments),
			"conflicts_declared":        len(conflicts),
			"conflicts_by_proposal":     conflictsByProposal(conflicts),
		},
	})
}

// conflictsByProposal counts the declared conflicts of interest per proposal and reason, most
// declared first (VOT-17). It never says who declared them (DEC-52).
func conflictsByProposal(conflicts []*vote.ConflictDeclaration) []gin.H {
	type counts struct{ total, institutional, personal int }
	byProposal := make(map[uuid.UUID]*counts)
	for _, c := range conflicts {
		n, ok := byProposal[c.AttachmentID]
		if !ok {
			n = &counts{}
			byProposal[c.AttachmentID] = n
		}
		n.total++
		if c.Reason == vote.ConflictReasonInstitutional {
			n.institutional++
		} else {
			n.personal++
		}
	}
	ids := make([]uuid.UUID, 0, len(byProposal))
	for id := range byProposal {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if a, b := byProposal[ids[i]].total, byProposal[ids[j]].total; a != b {
			return a > b
		}
		return ids[i].String() < ids[j].String()
	})
	out := make([]gin.H, 0, len(ids))
	for _, id := range ids {
		n := byProposal[id]
		out = append(out, gin.H{
			"attachment_id": id.String(),
			"count":         n.total,
			"institutional": n.institutional,
			"personal":      n.personal,
		})
	}
	return out
}

// Helper function to get participant voting status
func participantVotingStatus(assignments []*vote.Assignment) map[string]bool {
	status := make(map[string]bool)
	for _, assignment := range assignments {
		status[assignment.ParticipantID.String()] = assignment.IsCompleted
	}
	return status
}

// GetVotingConfiguration handles GET /api/v1/events/{event_id}/voting-config
func (h *DistributedVoteHandler) GetVotingConfiguration(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("retrieving voting configuration", "event_id", eventID)

	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "event_id is required",
			"code":  "MISSING_EVENT_ID",
		})
		return
	}

	if _, err := uuid.Parse(eventID); err != nil {
		h.log.Warn("invalid event_id format", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid event_id format",
			"code":  "INVALID_EVENT_ID",
		})
		return
	}

	// Get voting configuration
	config, err := h.configRepo.GetByEventID(eventID)
	if err != nil {
		if errors.Is(err, postgres.ErrVotingConfigurationNotFound) {
			h.log.Debug("voting configuration not found", "event_id", eventID)
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Voting configuration not found for this event",
				"code":  "CONFIG_NOT_FOUND",
			})
			return
		}
		h.log.Error("failed to retrieve voting configuration", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve voting configuration",
			"code":  "CONFIG_LOOKUP_ERROR",
		})
		return
	}

	// k is the number of proposals the voting opened with: one assignment per evaluator. A
	// configuration created as a separate step in participation has no assignments yet, and
	// counts the proposals uploaded so far.
	k, err := h.proposalsInVoting(eventID)
	if err != nil {
		h.log.Error("failed to count the proposals of the voting", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve voting configuration",
			"code":  "CONFIG_LOOKUP_ERROR",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"id":                               config.ID.String(),
			"event_id":                         config.EventID.String(),
			"attachments_per_evaluator":        config.AttachmentsPerEvaluator,
			"quality_level":                    config.QualityLevel,
			"quality_good_threshold":           config.QualityGoodThreshold,
			"quality_bad_threshold":            config.QualityBadThreshold,
			"adjustment_magnitude":             config.AdjustmentMagnitude,
			"recommended_adjustment_magnitude": vote.RecommendedAdjustmentMagnitude(k, config.AttachmentsPerEvaluator),
			"min_evaluations_per_file":         config.MinEvaluationsPerFile,
			"non_evaluator_sanction":           sanctionOrDefault(config.NonEvaluatorSanction),
			"non_evaluator_penalty":            config.NonEvaluatorPenalty,
			"created_at":                       config.CreatedAt,
		},
	})
}

// proposalsInVoting returns k: the assignments of the event once the voting opened, or the
// proposals uploaded so far before that.
func (h *DistributedVoteHandler) proposalsInVoting(eventID string) (int, error) {
	assignments, err := h.voteRepo.GetAssignmentsByEventID(eventID)
	if err != nil {
		return 0, err
	}
	if len(assignments) > 0 {
		return len(assignments), nil
	}
	attachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		return 0, err
	}
	return len(attachments), nil
}

// DeleteVotingConfiguration handles DELETE /api/events/{event_id}/voting-config
func (h *DistributedVoteHandler) DeleteVotingConfiguration(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("deleting voting configuration", "event_id", eventID)

	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "event_id is required",
			"code":  "MISSING_EVENT_ID",
		})
		return
	}

	// Check if event exists
	eventObj, err := h.eventRepo.GetByID(eventID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Event not found",
			"code":  "EVENT_NOT_FOUND",
		})
		return
	}

	// Check if assignments have been generated - cannot delete if they exist
	existingAssignments, err := h.voteRepo.GetAssignmentsByEventID(eventID)
	if err == nil && len(existingAssignments) > 0 {
		h.log.Warn("cannot delete config, assignments already generated",
			"event_id", eventID,
			"assignments_count", len(existingAssignments))
		c.JSON(http.StatusBadRequest, gin.H{
			"error":             "Cannot delete voting configuration after assignments have been generated",
			"code":              "ASSIGNMENTS_EXIST",
			"details":           fmt.Sprintf("Found %d existing assignments. Delete assignments first if you need to reconfigure.", len(existingAssignments)),
			"assignments_count": len(existingAssignments),
		})
		return
	}

	// Allow deletion in participation or voting stages (before assignments are generated)
	// More flexible than before - was only registration stage
	if eventObj.Stage != event.StageParticipation && eventObj.Stage != event.StageVoting {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":          "Voting configuration can only be deleted during participation or voting stages (before assignments are generated)",
			"code":           "INVALID_EVENT_STAGE",
			"current_stage":  eventObj.Stage.String(),
			"allowed_stages": []string{"participation", "voting"},
		})
		return
	}

	// Check if configuration exists
	existingConfig, err := h.configRepo.GetByEventID(eventID)
	if err != nil || existingConfig == nil {
		h.log.Warn("voting configuration not found for deletion", "event_id", eventID)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Voting configuration not found for this event",
			"code":  "CONFIG_NOT_FOUND",
		})
		return
	}

	// Delete configuration
	if err := h.configRepo.Delete(eventID); err != nil {
		h.log.Error("failed to delete voting configuration", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to delete voting configuration",
			"code":  "DB_DELETE_ERROR",
		})
		return
	}

	h.log.Info("voting configuration deleted successfully",
		"event_id", eventID,
		"config_id", existingConfig.ID,
		"stage", eventObj.Stage.String())

	c.JSON(http.StatusOK, gin.H{
		"message": "Voting configuration deleted successfully. You can now create a new configuration.",
		"code":    "CONFIG_DELETED",
		"deleted_config": gin.H{
			"id":                        existingConfig.ID.String(),
			"attachments_per_evaluator": existingConfig.AttachmentsPerEvaluator,
		},
	})
}

// PreviewVotingConfiguration handles GET /api/v1/events/{event_id}/voting-config/preview
// It uses the same bounds that validate the opening of the voting stage, so the
// client does not have to recompute m.
func (h *DistributedVoteHandler) PreviewVotingConfiguration(c *gin.Context) {
	eventID := c.Param("event_id")

	h.log.Debug("previewing voting configuration", "event_id", eventID)

	if eventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "event_id is required",
			"code":  "MISSING_EVENT_ID",
		})
		return
	}

	if _, err := uuid.Parse(eventID); err != nil {
		h.log.Warn("invalid event_id format", "event_id", eventID, "error", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid event_id format",
			"code":  "INVALID_EVENT_ID",
		})
		return
	}

	if _, err := h.eventRepo.GetByID(eventID); err != nil {
		h.log.Error("event not found", "event_id", eventID, "error", err)
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Event not found",
			"code":  "EVENT_NOT_FOUND",
		})
		return
	}

	participants, err := h.userRepo.GetEventParticipants(eventID)
	if err != nil {
		h.log.Error("failed to get participants", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get participants",
			"code":  "PARTICIPANTS_ERROR",
		})
		return
	}

	attachments, err := h.attachmentRepo.GetByEventID(eventID)
	if err != nil {
		h.log.Error("failed to get attachments", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get attachments",
			"code":  "ATTACHMENTS_ERROR",
		})
		return
	}

	k := len(attachments)
	minM, maxM, recommendedM := vote.VotingBounds(k)

	// The recommended n for each accepted m, keyed by m, so the web follows the m the author
	// picks without computing n (VOT-01, VOT-14).
	adjustmentByM := gin.H{}
	for m := minM; m >= 1 && m <= maxM; m++ {
		adjustmentByM[strconv.Itoa(m)] = vote.RecommendedAdjustmentMagnitude(k, m)
	}
	defaultAdjustment := vote.RecommendedAdjustmentMagnitude(k, recommendedM)

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"participants_count":          len(participants),
			"participants_with_proposal":  k,
			"can_open_voting":             k >= minProposalsToVote,
			"min_m":                       minM,
			"max_m":                       maxM,
			"recommended_m":               recommendedM,
			"max_adjustment_magnitude":    vote.MaxAdjustmentMagnitude(k),
			"recommended_adjustment_by_m": adjustmentByM,
			// The levels the author can choose, from the least to the most demanding; their
			// thresholds are not shown (VOT-01, VOT-19).
			"quality_levels": vote.QualityLevelOrder,
			"defaults": gin.H{
				"quality_level":          vote.QualityBalanced,
				"adjustment_magnitude":   defaultAdjustment,
				"non_evaluator_sanction": vote.SanctionExclusion,
				"non_evaluator_penalty":  vote.DefaultNonEvaluatorPenaltyFor(defaultAdjustment),
			},
		},
	})
}
