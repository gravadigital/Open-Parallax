package vote

import (
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
)

const (
	// The default quality thresholds (DEC-37): with m = 8, an evaluator who ranks at random
	// falls at or below 0.45 most of the time, and an honest one with noise almost never does.
	DefaultQualityGoodThreshold  = 0.7
	DefaultQualityBadThreshold   = 0.45
	DefaultMinEvaluationsPerFile = 3

	// MinAdjustmentMagnitude and MaxAdjustmentMagnitudeLimit bound n in any event; the cap
	// for k proposals is MaxAdjustmentMagnitude(k) (DEC-36).
	MinAdjustmentMagnitude      = 1
	MaxAdjustmentMagnitudeLimit = 10

	// minDefaultNonEvaluatorPenalty is the floor of the default penalty, max(10, 2n) (DEC-38).
	minDefaultNonEvaluatorPenalty = 10
	MinNonEvaluatorPenalty        = 1
	MaxNonEvaluatorPenalty        = 100

	// minimumM and recommendedM are the bounds of m below k − 1 (DEC-35): with m = 2 the
	// quality Q is only 0 or 1, and the audit of 18/11/2026 shows m ≈ 8 is enough.
	minimumM     = 3
	recommendedM = 8
	// maximumM is the bound of m in any event (VOT-E21, the valid_m_parameter CHECK).
	maximumM = 50

	// minThresholdGapCents mirrors the valid_quality_thresholds CHECK (0.1),
	// compared in hundredths because the column is decimal(3,2).
	minThresholdGapCents = 10
)

var (
	ErrInvalidThresholds = errors.New("invalid quality thresholds")
	ErrMExceedsEvaluable = errors.New("attachments per evaluator exceeds evaluable proposals")
	ErrMathConstraint    = errors.New("voting configuration violates mathematical constraints")
	ErrInvalidSanction   = errors.New("invalid non-evaluator sanction")
)

// ConfigInput carries the organizer's choices; nil fields take the default.
type ConfigInput struct {
	AttachmentsPerEvaluator int
	QualityGoodThreshold    *float64
	QualityBadThreshold     *float64
	AdjustmentMagnitude     *int
	MinEvaluationsPerFile   *int
	NonEvaluatorSanction    *string
	NonEvaluatorPenalty     *int
}

// VotingBounds returns the accepted range for m given k proposals, where evaluators are exactly
// the participants who own one of them (VOT-04, DEC-35): from min(3, k − 1) to k − 1, never
// above 50 (VOT-E21), with min(8, k − 1) recommended. An m below the recommended one is accepted.
func VotingBounds(k int) (minM, maxM, recommended int) {
	maxM = min(max(k-1, 0), maximumM)
	if maxM == 0 {
		return 0, 0, 0
	}
	return min(minimumM, maxM), maxM, min(recommendedM, maxM)
}

// MaxAdjustmentMagnitude is the cap of n for k proposals: max(1, ⌊k/10⌋), never above 10
// (VOT-04, DEC-36). It applies to a chosen n as well as to the recommended one.
func MaxAdjustmentMagnitude(k int) int {
	return min(max(MinAdjustmentMagnitude, k/10), MaxAdjustmentMagnitudeLimit)
}

// RecommendedAdjustmentMagnitude is the default n for k proposals and m evaluations each:
// k / (4·√m) rounded, between 1 and the cap (VOT-04, DEC-36). It is about two thirds of the
// simulated deviation of a proposal's place in G, 0.4·k/√m.
func RecommendedAdjustmentMagnitude(k, m int) int {
	limit := MaxAdjustmentMagnitude(k)
	if m < 1 {
		return limit
	}
	n := int(math.Round(float64(k) / (4 * math.Sqrt(float64(m)))))
	return min(max(n, MinAdjustmentMagnitude), limit)
}

// DefaultNonEvaluatorPenaltyFor is the default penalty for n: max(10, 2n) places, so not
// evaluating always costs more than evaluating badly (VOT-02, DEC-38).
func DefaultNonEvaluatorPenaltyFor(n int) int {
	return min(max(minDefaultNonEvaluatorPenalty, 2*n), MaxNonEvaluatorPenalty)
}

// BuildVotingConfiguration applies defaults and validates the result against
// k proposals, with n = k evaluators.
func BuildVotingConfiguration(eventID uuid.UUID, in ConfigInput, k int) (*VotingConfiguration, error) {
	m := in.AttachmentsPerEvaluator
	cfg := &VotingConfiguration{
		ID:                      uuid.New(),
		EventID:                 eventID,
		AttachmentsPerEvaluator: m,
		QualityGoodThreshold:    DefaultQualityGoodThreshold,
		QualityBadThreshold:     DefaultQualityBadThreshold,
		AdjustmentMagnitude:     RecommendedAdjustmentMagnitude(k, m),
		MinEvaluationsPerFile:   min(DefaultMinEvaluationsPerFile, m),
		NonEvaluatorSanction:    SanctionExclusion,
	}
	if in.QualityGoodThreshold != nil {
		cfg.QualityGoodThreshold = *in.QualityGoodThreshold
	}
	if in.QualityBadThreshold != nil {
		cfg.QualityBadThreshold = *in.QualityBadThreshold
	}
	if in.AdjustmentMagnitude != nil {
		cfg.AdjustmentMagnitude = *in.AdjustmentMagnitude
	}
	if in.MinEvaluationsPerFile != nil {
		cfg.MinEvaluationsPerFile = *in.MinEvaluationsPerFile
	}
	if in.NonEvaluatorSanction != nil {
		cfg.NonEvaluatorSanction = *in.NonEvaluatorSanction
	}
	// Without a chosen penalty, it follows the final n (DEC-38).
	cfg.NonEvaluatorPenalty = DefaultNonEvaluatorPenaltyFor(cfg.AdjustmentMagnitude)
	if in.NonEvaluatorPenalty != nil {
		cfg.NonEvaluatorPenalty = *in.NonEvaluatorPenalty
	}
	if !IsValidSanction(cfg.NonEvaluatorSanction) {
		return nil, fmt.Errorf("%w: %q (expected %q or %q)",
			ErrInvalidSanction, cfg.NonEvaluatorSanction, SanctionExclusion, SanctionPenalty)
	}
	if cfg.NonEvaluatorPenalty < MinNonEvaluatorPenalty || cfg.NonEvaluatorPenalty > MaxNonEvaluatorPenalty {
		return nil, fmt.Errorf("%w: penalty %d (expected %d to %d places)",
			ErrInvalidSanction, cfg.NonEvaluatorPenalty, MinNonEvaluatorPenalty, MaxNonEvaluatorPenalty)
	}

	good := int(math.Round(cfg.QualityGoodThreshold * 100))
	bad := int(math.Round(cfg.QualityBadThreshold * 100))
	if good <= bad || good-bad < minThresholdGapCents {
		return nil, fmt.Errorf("%w: good=%v bad=%v (good must exceed bad by at least 0.1)",
			ErrInvalidThresholds, cfg.QualityGoodThreshold, cfg.QualityBadThreshold)
	}

	minM, maxM, _ := VotingBounds(k)
	if m > maxM {
		return nil, fmt.Errorf("%w: m=%d, maximum %d for %d proposals", ErrMExceedsEvaluable, m, maxM, k)
	}
	if m < minM {
		return nil, fmt.Errorf("%w: m=%d, minimum %d for %d proposals", ErrMathConstraint, m, minM, k)
	}
	if need := k * cfg.MinEvaluationsPerFile; k*m < need {
		return nil, fmt.Errorf("%w: insufficient total evaluations, need %d, have %d", ErrMathConstraint, need, k*m)
	}
	if err := checkAdjustmentMagnitude(cfg.AdjustmentMagnitude, k); err != nil {
		return nil, err
	}
	return cfg, nil
}

// checkAdjustmentMagnitude rejects an n outside 1 to its cap for k proposals (VOT-E5).
func checkAdjustmentMagnitude(n, k int) error {
	if limit := MaxAdjustmentMagnitude(k); n < MinAdjustmentMagnitude || n > limit {
		return fmt.Errorf("%w: adjustment magnitude n=%d, allowed %d to %d for %d proposals",
			ErrMathConstraint, n, MinAdjustmentMagnitude, limit, k)
	}
	return nil
}
