package vote

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Vote represents a ranking vote for an attachment by a participant
type Vote struct {
	ID                    uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID               uuid.UUID `json:"event_id" gorm:"type:uuid;not null"`
	AssignmentID          uuid.UUID `json:"assignment_id" gorm:"type:uuid;not null"`
	VoterID               uuid.UUID `json:"voter_id" gorm:"type:uuid;not null"`
	AttachmentID          uuid.UUID `json:"attachment_id" gorm:"type:uuid;not null"`
	RankPosition          int       `json:"rank_position" gorm:"not null"` // 1 = best, higher numbers = worse
	Score                 *float64  `json:"score" gorm:"type:decimal(10,4)"`
	Confidence            *float64  `json:"confidence" gorm:"type:decimal(3,2)"`
	EvaluationTimeSeconds *int      `json:"evaluation_time_seconds"`
	Notes                 string    `json:"notes" gorm:"type:text"`
	IsQualityVote         *bool     `json:"is_quality_vote"`
	VotedAt               time.Time `json:"voted_at" gorm:"autoCreateTime"`

	// Relations - loaded through repositories when needed to avoid circular imports
}

// Assignment represents the distributed assignment of attachments to evaluators
type Assignment struct {
	ID                  uuid.UUID      `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID             uuid.UUID      `json:"event_id" gorm:"type:uuid;not null"`
	ParticipantID       uuid.UUID      `json:"participant_id" gorm:"type:uuid;not null"`
	AttachmentIDs       pq.StringArray `json:"attachment_ids" gorm:"type:uuid[]"` // Array of UUIDs
	AssignmentRound     int            `json:"assignment_round" gorm:"default:1"`
	IsCompleted         bool           `json:"is_completed" gorm:"default:false"`
	CompletedAt         *time.Time     `json:"completed_at"`
	QualityScore        *float64       `json:"quality_score" gorm:"type:decimal(5,4)"` // Q_i score
	ExpertiseMatchScore *float64       `json:"expertise_match_score" gorm:"type:decimal(3,2)"`
	ConflictOfInterest  bool           `json:"conflict_of_interest" gorm:"default:false"`
	CreatedAt           time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           time.Time      `json:"updated_at" gorm:"autoUpdateTime"`

	// Relations - loaded through repositories when needed to avoid circular imports
	Votes []Vote `json:"votes,omitempty" gorm:"foreignKey:AssignmentID"`
}

// VotingResults represents the calculated results
type VotingResults struct {
	ID                      uuid.UUID             `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID                 uuid.UUID             `json:"event_id" gorm:"type:uuid;not null;uniqueIndex"`
	GlobalRanking           AttachmentResultSlice `json:"global_ranking" gorm:"type:jsonb"`
	ParticipantQualities    ParticipantQualityMap `json:"participant_qualities" gorm:"type:jsonb"`
	AdjustedRanking         AttachmentResultSlice `json:"adjusted_ranking" gorm:"type:jsonb"`
	TotalParticipants       int                   `json:"total_participants"`
	TotalVotes              int                   `json:"total_votes"`
	AttachmentsPerEvaluator int                   `json:"attachments_per_evaluator"` // m parameter
	CalculatedAt            time.Time             `json:"calculated_at" gorm:"autoCreateTime"`
	UpdatedAt               time.Time             `json:"updated_at" gorm:"autoUpdateTime"`

	// Relations - loaded through repositories when needed to avoid circular imports
}

// VotingConfiguration represents the mathematical parameters for the voting system
type VotingConfiguration struct {
	ID                      uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID                 uuid.UUID `json:"event_id" gorm:"type:uuid;not null;uniqueIndex"`
	AttachmentsPerEvaluator int       `json:"attachments_per_evaluator"` // m parameter
	// QualityLevel is the level the author chose (#779); nil only in a configuration stored
	// before #779 whose thresholds were not 0.70 and 0.45. The thresholds are the ones the level
	// had in the deploy when the voting opened, and never change after (DEC-63).
	QualityLevel          *QualityLevel `json:"quality_level" gorm:"type:quality_level"`
	QualityGoodThreshold  float64       `json:"quality_good_threshold"` // Q_good
	QualityBadThreshold   float64       `json:"quality_bad_threshold"`  // Q_bad
	AdjustmentMagnitude   int           `json:"adjustment_magnitude"`   // n parameter
	MinEvaluationsPerFile int           `json:"min_evaluations_per_file"`
	// NonEvaluatorSanction is what happens to the proposal of someone who did not complete
	// their ranking: SanctionExclusion (Merrifield & Saari 2009) or SanctionPenalty.
	NonEvaluatorSanction string `json:"non_evaluator_sanction" gorm:"size:20;not null;default:'exclusion'"`
	// NonEvaluatorPenalty is how many places that proposal drops under SanctionPenalty.
	// It has no default in the database: the api always writes it (DEC-38).
	NonEvaluatorPenalty int       `json:"non_evaluator_penalty" gorm:"not null"`
	CreatedAt           time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	// Relations - loaded through repositories when needed to avoid circular imports
}

// Sanctions for a participant who did not complete their ranking by the end of voting. In both
// cases their partial votes are discarded.
const (
	// SanctionExclusion removes their proposal from the adjusted ranking G', as the paper says.
	SanctionExclusion = "exclusion"
	// SanctionPenalty keeps their proposal in G' but moves it NonEvaluatorPenalty places down.
	SanctionPenalty = "penalty"
)

// IsValidSanction reports whether s is one of the supported sanctions.
func IsValidSanction(s string) bool {
	return s == SanctionExclusion || s == SanctionPenalty
}

// AttachmentResult represents the MBC score and ranking for an attachment
type AttachmentResult struct {
	AttachmentID    uuid.UUID `json:"attachment_id"`
	Filename        string    `json:"filename"`
	ParticipantID   uuid.UUID `json:"participant_id"`
	ParticipantName string    `json:"participant_name,omitempty"`
	MBCScore        float64   `json:"mbc_score"`
	GlobalRank      int       `json:"global_rank"`
	AdjustedRank    int       `json:"adjusted_rank"`
	VoteCount       int       `json:"vote_count"`
	AverageRank     float64   `json:"average_rank"`
	// Unevaluated marks an attachment that received no votes: it has no position
	// (GlobalRank and AdjustedRank are 0) and comes after the ranked ones.
	Unevaluated bool `json:"unevaluated,omitempty"`
	// NonEvaluator marks an attachment whose owner did not complete their ranking.
	NonEvaluator bool `json:"non_evaluator,omitempty"`
	// Excluded marks an attachment left out of the adjusted ranking G' because its owner did
	// not evaluate (SanctionExclusion): AdjustedRank is 0 and it comes last. Its GlobalRank in
	// G is kept, since the votes it received are valid.
	Excluded bool `json:"excluded,omitempty"`
	// Adjustment is the shift the incentive applied to this proposal in G', in places relative
	// to the proposals of neutral evaluators: positive moves it up, negative down, 0 none.
	// AdjustmentReason says why (AdjustmentGoodEvaluator, AdjustmentBadEvaluator,
	// AdjustmentNonEvaluator). Both reveal how its author evaluated, so the public results
	// only show them to the proposal's owner and to the event's author and admins (RES-05).
	Adjustment       int    `json:"adjustment,omitempty"`
	AdjustmentReason string `json:"adjustment_reason,omitempty"`
}

// Reasons for the adjustment of a proposal in G'.
const (
	AdjustmentGoodEvaluator = "good_evaluator" // its author's Q reached the good threshold
	AdjustmentBadEvaluator  = "bad_evaluator"  // its author's Q fell to the bad threshold
	AdjustmentNonEvaluator  = "non_evaluator"  // its author did not complete their ranking
)

// HasAdjustedPosition reports whether the attachment has a place in the adjusted ranking G'.
func (r AttachmentResult) HasAdjustedPosition() bool {
	return !r.Unevaluated && !r.Excluded
}

// AttachmentResultSlice is a custom type for JSONB serialization
type AttachmentResultSlice []AttachmentResult

// Value implements driver.Valuer interface for JSONB serialization
func (a AttachmentResultSlice) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}
	return json.Marshal(a)
}

// Scan implements sql.Scanner interface for JSONB deserialization
func (a *AttachmentResultSlice) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to scan AttachmentResultSlice: expected []byte, got %T", value)
	}

	return json.Unmarshal(bytes, a)
}

// ParticipantQualityMap is a custom type for JSONB serialization
type ParticipantQualityMap map[string]float64

// Value implements driver.Valuer interface for JSONB serialization
func (p ParticipantQualityMap) Value() (driver.Value, error) {
	if p == nil {
		return nil, nil
	}
	return json.Marshal(p)
}

// Scan implements sql.Scanner interface for JSONB deserialization
func (p *ParticipantQualityMap) Scan(value interface{}) error {
	if value == nil {
		*p = nil
		return nil
	}

	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to scan ParticipantQualityMap: expected []byte, got %T", value)
	}

	return json.Unmarshal(bytes, p)
}

// TableName overrides the table name
func (Vote) TableName() string {
	return "votes"
}

// TableName overrides the table name
func (Assignment) TableName() string {
	return "assignments"
}

// TableName overrides the table name
func (VotingResults) TableName() string {
	return "voting_results"
}

// TableName overrides the table name
func (VotingConfiguration) TableName() string {
	return "voting_configurations"
}

// BeforeCreate will set a UUID rather than numeric ID.
func (v *Vote) BeforeCreate(tx *gorm.DB) error {
	if v.ID == uuid.Nil {
		v.ID = uuid.New()
	}
	return nil
}

// BeforeCreate will set a UUID rather than numeric ID.
func (a *Assignment) BeforeCreate(tx *gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}

// BeforeCreate will set a UUID rather than numeric ID.
func (vr *VotingResults) BeforeCreate(tx *gorm.DB) error {
	if vr.ID == uuid.Nil {
		vr.ID = uuid.New()
	}
	return nil
}

// BeforeCreate will set a UUID rather than numeric ID.
func (vc *VotingConfiguration) BeforeCreate(tx *gorm.DB) error {
	if vc.ID == uuid.Nil {
		vc.ID = uuid.New()
	}
	return nil
}

func NewVote(eventID, voterID, attachmentID uuid.UUID, rank int) *Vote {
	return &Vote{
		ID:           uuid.New(),
		EventID:      eventID,
		VoterID:      voterID,
		AttachmentID: attachmentID,
		RankPosition: rank,
		VotedAt:      time.Now(),
	}
}

// Validate checks if the vote data is valid
func (v *Vote) Validate() error {
	if v.EventID == uuid.Nil {
		return fmt.Errorf("event_id is required")
	}
	if v.VoterID == uuid.Nil {
		return fmt.Errorf("voter_id is required")
	}
	if v.AttachmentID == uuid.Nil {
		return fmt.Errorf("attachment_id is required")
	}
	if v.RankPosition <= 0 {
		return fmt.Errorf("rank_position must be positive")
	}
	// TODO: Add validation for rank_position <= max_assignments_per_evaluator
	return nil
}

func NewAssignment(eventID, participantID uuid.UUID, attachmentIDs []uuid.UUID) *Assignment {
	stringIDs := make(pq.StringArray, len(attachmentIDs))
	for i, id := range attachmentIDs {
		stringIDs[i] = id.String()
	}

	return &Assignment{
		ID:            uuid.New(),
		EventID:       eventID,
		ParticipantID: participantID,
		AttachmentIDs: stringIDs,
		IsCompleted:   false,
		CreatedAt:     time.Now(),
	}
}

// GetAttachmentUUIDs converts pq.StringArray back to []uuid.UUID
func (a *Assignment) GetAttachmentUUIDs() []uuid.UUID {
	uuids := make([]uuid.UUID, len(a.AttachmentIDs))
	for i, idStr := range a.AttachmentIDs {
		if uuid, err := uuid.Parse(idStr); err == nil {
			uuids[i] = uuid
		}
	}
	return uuids
}

// PositionOf returns the 1-based position of an attachment in the assignment.
// It is the single source for the "Propuesta n" label and the neutral download name.
func (a *Assignment) PositionOf(attachmentID uuid.UUID) (int, bool) {
	for i, idStr := range a.AttachmentIDs {
		if id, err := uuid.Parse(idStr); err == nil && id == attachmentID {
			return i + 1, true
		}
	}
	return 0, false
}

// MarkCompleted marks the assignment as completed
func (a *Assignment) MarkCompleted() {
	a.IsCompleted = true
	now := time.Now()
	a.CompletedAt = &now
	a.UpdatedAt = now
}

// Validate checks if the assignment data is valid
func (a *Assignment) Validate() error {
	if a.EventID == uuid.Nil {
		return fmt.Errorf("event_id is required")
	}
	if a.ParticipantID == uuid.Nil {
		return fmt.Errorf("participant_id is required")
	}
	if len(a.AttachmentIDs) == 0 {
		return fmt.Errorf("at least one attachment must be assigned")
	}
	// TODO: Add validation for maximum attachments per evaluator
	return nil
}

// GetProgress returns the completion progress of the assignment
func (a *Assignment) GetProgress() float64 {
	if len(a.AttachmentIDs) == 0 {
		return 0.0
	}
	if a.IsCompleted {
		return 1.0
	}
	// TODO: Calculate based on actual votes submitted vs total assignments
	return 0.0
}

// NewVotingConfiguration builds a configuration with the balanced level and its default
// thresholds. Without k it cannot recommend n, so it takes n = 1, the recommended value for fewer
// than 20 proposals; opening the voting builds the configuration with BuildVotingConfiguration
// instead.
func NewVotingConfiguration(eventID uuid.UUID, m int) *VotingConfiguration {
	level := QualityBalanced
	return &VotingConfiguration{
		ID:                      uuid.New(),
		EventID:                 eventID,
		AttachmentsPerEvaluator: m,
		QualityLevel:            &level,
		QualityGoodThreshold:    DefaultQualityGoodThreshold,
		QualityBadThreshold:     DefaultQualityBadThreshold,
		AdjustmentMagnitude:     MinAdjustmentMagnitude,
		MinEvaluationsPerFile:   DefaultMinEvaluationsPerFile,
		NonEvaluatorSanction:    SanctionExclusion,
		NonEvaluatorPenalty:     DefaultNonEvaluatorPenaltyFor(MinAdjustmentMagnitude),
		CreatedAt:               time.Now(),
	}
}

// Validate checks if the voting configuration is mathematically valid
func (vc *VotingConfiguration) Validate() error {
	if vc.EventID == uuid.Nil {
		return fmt.Errorf("event_id is required")
	}
	if vc.AttachmentsPerEvaluator <= 0 {
		return fmt.Errorf("attachments_per_evaluator must be positive")
	}
	if vc.QualityGoodThreshold <= vc.QualityBadThreshold {
		return fmt.Errorf("quality_good_threshold must be higher than quality_bad_threshold")
	}
	if vc.QualityGoodThreshold > 1.0 || vc.QualityBadThreshold < 0.0 {
		return fmt.Errorf("quality thresholds must be in [0, 1] range")
	}
	if vc.AdjustmentMagnitude < 0 {
		return fmt.Errorf("adjustment_magnitude must be non-negative")
	}
	if vc.MinEvaluationsPerFile <= 0 {
		return fmt.Errorf("min_evaluations_per_file must be positive")
	}
	if !IsValidSanction(vc.NonEvaluatorSanction) {
		return fmt.Errorf("non_evaluator_sanction must be %q or %q", SanctionExclusion, SanctionPenalty)
	}
	if vc.NonEvaluatorPenalty < MinNonEvaluatorPenalty || vc.NonEvaluatorPenalty > MaxNonEvaluatorPenalty {
		return fmt.Errorf("non_evaluator_penalty must be between %d and %d", MinNonEvaluatorPenalty, MaxNonEvaluatorPenalty)
	}
	return nil
}
