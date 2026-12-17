package vote

import (
	"errors"
	"math/rand"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Reasons an evaluator gives when declaring a conflict of interest (VOT-15).
const (
	ConflictReasonInstitutional = "institutional"
	ConflictReasonPersonal      = "personal"
)

// IsValidConflictReason reports whether r is one of the reasons an evaluator can give.
func IsValidConflictReason(r string) bool {
	return r == ConflictReasonInstitutional || r == ConflictReasonPersonal
}

// ConflictDeclaration is a conflict of interest an evaluator declared with a proposal of their
// assignment (VOT-15). It is final: there is no way to withdraw it. ReplacementAttachmentID is the
// proposal that took its place, or nil when there was none (DEC-51).
type ConflictDeclaration struct {
	ID                      uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	EventID                 uuid.UUID  `json:"event_id" gorm:"type:uuid;not null"`
	AssignmentID            uuid.UUID  `json:"assignment_id" gorm:"type:uuid;not null"`
	ParticipantID           uuid.UUID  `json:"participant_id" gorm:"type:uuid;not null"`
	AttachmentID            uuid.UUID  `json:"attachment_id" gorm:"type:uuid;not null"`
	Reason                  string     `json:"reason" gorm:"type:conflict_reason;not null"`
	ReplacementAttachmentID *uuid.UUID `json:"replacement_attachment_id" gorm:"type:uuid"`
	DeclaredAt              time.Time  `json:"declared_at" gorm:"not null"`
}

// TableName overrides the table name.
func (ConflictDeclaration) TableName() string {
	return "conflict_declarations"
}

// BeforeCreate sets a UUID rather than relying on the database default.
func (c *ConflictDeclaration) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}

// ConflictLimit is how many conflicts of interest an evaluator may declare in an event with m
// proposals per evaluator: max(1, ⌊m/4⌋) (DEC-48, INV-16).
func ConflictLimit(m int) int {
	return max(1, m/4)
}

// Reasons a declaration is refused by the rules of the assignment (VOT-E23 to VOT-E26).
var (
	ErrConflictLimitReached    = errors.New("the evaluator already declared every conflict the event allows")
	ErrRankingAlreadySubmitted = errors.New("the evaluator already submitted their ranking")
	ErrConflictNotAssigned     = errors.New("the proposal is not in the evaluator's assignment")
	ErrConflictNotAllowed      = errors.New("the declaration would leave too few proposals or evaluators")
)

// What a declaration must leave (DEC-51): the evaluator with at least two proposals to rank, and
// the conflicted proposal with at least one evaluator.
const (
	minProposalsAfterConflict  = 2
	minEvaluatorsAfterConflict = 1
)

// ConflictInput is everything the rules of a declaration look at, read with the assignment locked
// (GAR-29).
type ConflictInput struct {
	// Assigned are the proposals of the assignment, in its order ("Propuesta N").
	Assigned []uuid.UUID
	// Completed says whether the evaluator already submitted their ranking.
	Completed bool
	// M is the event's m; Declared, the proposals the evaluator already declared a conflict with.
	M        int
	Declared []uuid.UUID
	// Own is the evaluator's own proposal (uuid.Nil if none).
	Own uuid.UUID
	// Evaluators counts, for every proposal of the voting, the assignments that include it now.
	Evaluators map[uuid.UUID]int
	// Conflicted is the proposal the evaluator declares a conflict with.
	Conflicted uuid.UUID
}

// ConflictPlan is what a declaration changes: the assignment's new proposals and the proposal
// that took the conflicted one's place, nil if there was none.
type ConflictPlan struct {
	Assigned    []uuid.UUID
	Replacement *uuid.UUID
}

// PlanConflict applies the rules of VOT-15 and DEC-50/DEC-51 to a declaration. The replacement is
// one of the proposals with the fewest evaluators, at random among them, that is not the
// evaluator's own, one already assigned to them or one they already declared a conflict with; it
// takes the conflicted one's place in the assignment, so its "Propuesta N" is the same (VOT-16).
// Without a replacement the proposal just leaves the assignment, unless the evaluator would keep
// fewer than two proposals or the conflicted proposal would be left without evaluators.
func PlanConflict(in ConflictInput, rng *rand.Rand) (ConflictPlan, error) {
	if in.Completed {
		return ConflictPlan{}, ErrRankingAlreadySubmitted
	}
	index := -1
	for i, id := range in.Assigned {
		if id == in.Conflicted {
			index = i
			break
		}
	}
	if index < 0 {
		return ConflictPlan{}, ErrConflictNotAssigned
	}
	if len(in.Declared) >= ConflictLimit(in.M) {
		return ConflictPlan{}, ErrConflictLimitReached
	}

	excluded := map[uuid.UUID]bool{in.Own: true, in.Conflicted: true}
	for _, id := range in.Assigned {
		excluded[id] = true
	}
	for _, id := range in.Declared {
		excluded[id] = true
	}
	var candidates []uuid.UUID
	fewest := -1
	for id, n := range in.Evaluators {
		if excluded[id] {
			continue
		}
		switch {
		case fewest < 0 || n < fewest:
			fewest, candidates = n, []uuid.UUID{id}
		case n == fewest:
			candidates = append(candidates, id)
		}
	}

	next := append([]uuid.UUID{}, in.Assigned...)
	if len(candidates) == 0 {
		if len(in.Assigned)-1 < minProposalsAfterConflict || in.Evaluators[in.Conflicted]-1 < minEvaluatorsAfterConflict {
			return ConflictPlan{}, ErrConflictNotAllowed
		}
		return ConflictPlan{Assigned: append(next[:index], next[index+1:]...)}, nil
	}
	if in.Evaluators[in.Conflicted]-1 < minEvaluatorsAfterConflict {
		return ConflictPlan{}, ErrConflictNotAllowed
	}
	// Sorted first, so the same random source always picks the same one.
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].String() < candidates[j].String() })
	replacement := candidates[rng.Intn(len(candidates))]
	next[index] = replacement
	return ConflictPlan{Assigned: next, Replacement: &replacement}, nil
}

// DraftAfterConflict is the draft once a conflict was declared (VOT-16): without the conflicted
// proposal, the rest keep their order (renumbered from 1) and the replacement, if any, goes last.
// A draft left empty stays empty: the web then shows the assignment's own order.
func DraftAfterConflict(draft DraftRankings, conflicted uuid.UUID, replacement *uuid.UUID) DraftRankings {
	kept := make(DraftRankings, 0, len(draft)+1)
	for _, r := range draft {
		if r.AttachmentID != conflicted {
			kept = append(kept, r)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Rank < kept[j].Rank })
	for i := range kept {
		kept[i].Rank = i + 1
	}
	if replacement != nil && len(kept) > 0 {
		kept = append(kept, DraftRanking{AttachmentID: *replacement, Rank: len(kept) + 1})
	}
	return kept
}

// ToStringArray converts proposal ids to the assignment's column type.
func ToStringArray(ids []uuid.UUID) pq.StringArray {
	out := make(pq.StringArray, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
