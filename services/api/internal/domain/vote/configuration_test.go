package vote

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVotingBounds(t *testing.T) {
	tests := []struct {
		k                        int
		minM, maxM, recommendedM int
	}{
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{2, 1, 1, 1},
		{3, 2, 2, 2},
		{4, 3, 3, 3},
		{5, 3, 4, 4},
		{9, 3, 8, 8},
		{10, 3, 9, 8},
		{16, 3, 15, 8},
		{51, 3, 50, 8},
		// m never exceeds 50, the bound of VOT-E21 and of the database.
		{52, 3, 50, 8},
		{100, 3, 50, 8},
	}
	for _, tt := range tests {
		minM, maxM, recommendedM := VotingBounds(tt.k)
		assert.Equal(t, [3]int{tt.minM, tt.maxM, tt.recommendedM}, [3]int{minM, maxM, recommendedM}, "[VOT-04] k=%d", tt.k)
	}
}

func TestMaxAdjustmentMagnitude(t *testing.T) {
	for k, want := range map[int]int{3: 1, 9: 1, 10: 1, 19: 1, 20: 2, 30: 3, 50: 5, 99: 9, 100: 10, 150: 10} {
		assert.Equal(t, want, MaxAdjustmentMagnitude(k), "[VOT-04] k=%d: the cap is max(1, floor(k/10))", k)
	}
}

func TestRecommendedAdjustmentMagnitude(t *testing.T) {
	tests := []struct{ k, m, want int }{
		// The examples of the specification, with m = 8.
		{10, 8, 1},
		{30, 8, 3},
		{50, 8, 4},
		{100, 8, 9},
		// k / (4·√m) above the cap is capped; below 1 it is 1.
		{100, 3, 10},
		{40, 3, 4},
		{3, 2, 1},
		{20, 19, 1},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, RecommendedAdjustmentMagnitude(tt.k, tt.m), "[VOT-04] k=%d m=%d", tt.k, tt.m)
	}
}

func TestDefaultNonEvaluatorPenaltyFor(t *testing.T) {
	for n, want := range map[int]int{1: 10, 3: 10, 5: 10, 6: 12, 9: 18, 10: 20} {
		assert.Equal(t, want, DefaultNonEvaluatorPenaltyFor(n), "[VOT-02] n=%d: the default penalty is max(10, 2n)", n)
	}
}

func ptr[T any](v T) *T { return &v }

func TestBuildVotingConfiguration_AppliesDefaults(t *testing.T) {
	eventID := uuid.New()
	cfg, err := BuildVotingConfiguration(eventID, ConfigInput{AttachmentsPerEvaluator: 2}, 3, DefaultQualityLevels())
	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, cfg.ID)
	assert.Equal(t, eventID, cfg.EventID)
	assert.Equal(t, 2, cfg.AttachmentsPerEvaluator)
	require.NotNil(t, cfg.QualityLevel)
	assert.Equal(t, QualityBalanced, *cfg.QualityLevel, "[VOT-02] the default level is balanced")
	assert.Equal(t, 0.7, cfg.QualityGoodThreshold, "[VOT-02] default good threshold")
	assert.Equal(t, 0.45, cfg.QualityBadThreshold, "[VOT-02] default bad threshold")
	assert.Equal(t, 1, cfg.AdjustmentMagnitude, "[VOT-02] default n is the recommended one for k and m")
	assert.Equal(t, 2, cfg.MinEvaluationsPerFile)
	assert.Equal(t, 10, cfg.NonEvaluatorPenalty, "[VOT-02] default penalty is max(10, 2n)")
}

func TestBuildVotingConfiguration_DefaultAdjustmentFollowsKAndM(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 8}, 100, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 9, cfg.AdjustmentMagnitude, "[VOT-02] k=100, m=8 gives n=9")
	assert.Equal(t, 18, cfg.NonEvaluatorPenalty, "[VOT-02] penalty max(10, 2·9)")

	cfg, err = BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 3}, 100, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 10, cfg.AdjustmentMagnitude, "[VOT-02] the recommended n never exceeds the cap")
}

func TestBuildVotingConfiguration_DefaultPenaltyUsesTheChosenAdjustment(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 8, AdjustmentMagnitude: ptr(7)}, 100, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 7, cfg.AdjustmentMagnitude)
	assert.Equal(t, 14, cfg.NonEvaluatorPenalty, "[VOT-02] the default penalty uses the final n")

	cfg, err = BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 8, AdjustmentMagnitude: ptr(7), NonEvaluatorPenalty: ptr(5)}, 100, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 5, cfg.NonEvaluatorPenalty, "[VOT-02] a chosen penalty is kept")
}

func TestBuildVotingConfiguration_RejectsMAboveFifty(t *testing.T) {
	_, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 51}, 100, DefaultQualityLevels())
	assert.True(t, errors.Is(err, ErrMExceedsEvaluable), "[VOT-04] with 100 proposals m is at most 50: %v", err)
}

func TestBuildVotingConfiguration_AcceptsMBelowRecommended(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 3}, 20, DefaultQualityLevels())
	require.NoError(t, err, "[VOT-04] m between min(3, k-1) and the recommended one is accepted")
	assert.Equal(t, 3, cfg.AttachmentsPerEvaluator)
}

func TestBuildVotingConfiguration_AdjustmentAtTheCapIsAccepted(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 8, AdjustmentMagnitude: ptr(3)}, 30, DefaultQualityLevels())
	require.NoError(t, err, "[VOT-04] n equal to max(1, floor(k/10)) is accepted")
	assert.Equal(t, 3, cfg.AdjustmentMagnitude)
}

func TestBuildVotingConfiguration_DefaultMinEvaluationsCapsAtThree(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 3}, 4, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 3, cfg.MinEvaluationsPerFile)

	cfg, err = BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 7}, 10, DefaultQualityLevels())
	require.NoError(t, err)
	assert.Equal(t, 3, cfg.MinEvaluationsPerFile)
}

func TestBuildVotingConfiguration_Errors(t *testing.T) {
	tests := []struct {
		name string
		in   ConfigInput
		k    int
		want error
	}{
		{"[VOT-E3] a level that is not flexible, balanced or strict", ConfigInput{AttachmentsPerEvaluator: 2, QualityLevel: ptr("extreme")}, 3, ErrInvalidThresholds},
		{"[VOT-E3] an empty level", ConfigInput{AttachmentsPerEvaluator: 2, QualityLevel: ptr("")}, 3, ErrInvalidThresholds},
		{"[VOT-E3] a request that brings quality thresholds", ConfigInput{AttachmentsPerEvaluator: 2, QualityThresholdsSent: true}, 3, ErrInvalidThresholds},
		{"[VOT-E3] thresholds alongside a valid level", ConfigInput{AttachmentsPerEvaluator: 2, QualityLevel: ptr("strict"), QualityThresholdsSent: true}, 3, ErrInvalidThresholds},
		{"m above k-1", ConfigInput{AttachmentsPerEvaluator: 3}, 3, ErrMExceedsEvaluable},
		{"m below min", ConfigInput{AttachmentsPerEvaluator: 1}, 3, ErrMathConstraint},
		{"[VOT-E5] m below min(3, k-1)", ConfigInput{AttachmentsPerEvaluator: 2}, 20, ErrMathConstraint},
		{"[VOT-E5] adjustment above its cap", ConfigInput{AttachmentsPerEvaluator: 8, AdjustmentMagnitude: ptr(4)}, 30, ErrMathConstraint},
		{"[VOT-E5] adjustment above 1 with fewer than 20 proposals", ConfigInput{AttachmentsPerEvaluator: 2, AdjustmentMagnitude: ptr(2)}, 3, ErrMathConstraint},
		{"coverage", ConfigInput{AttachmentsPerEvaluator: 2, MinEvaluationsPerFile: ptr(3)}, 3, ErrMathConstraint},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildVotingConfiguration(uuid.New(), tt.in, tt.k, DefaultQualityLevels())
			require.Error(t, err)
			assert.True(t, errors.Is(err, tt.want), "got %v", err)
		})
	}
}

func TestBuildVotingConfiguration_SanctionDefaultsToExclusion(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 2}, 3, DefaultQualityLevels())
	require.NoError(t, err)

	assert.Equal(t, SanctionExclusion, cfg.NonEvaluatorSanction)
	assert.Equal(t, DefaultNonEvaluatorPenaltyFor(cfg.AdjustmentMagnitude), cfg.NonEvaluatorPenalty)
}

func TestBuildVotingConfiguration_AcceptsPenalty(t *testing.T) {
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{
		AttachmentsPerEvaluator: 2,
		NonEvaluatorSanction:    ptr(SanctionPenalty),
		NonEvaluatorPenalty:     ptr(25),
	}, 3, DefaultQualityLevels())
	require.NoError(t, err)

	assert.Equal(t, SanctionPenalty, cfg.NonEvaluatorSanction)
	assert.Equal(t, 25, cfg.NonEvaluatorPenalty)
}

func TestBuildVotingConfiguration_RejectsInvalidSanction(t *testing.T) {
	for name, in := range map[string]ConfigInput{
		"unknown sanction": {AttachmentsPerEvaluator: 2, NonEvaluatorSanction: ptr("warning")},
		"penalty of zero":  {AttachmentsPerEvaluator: 2, NonEvaluatorPenalty: ptr(0)},
		"penalty too big":  {AttachmentsPerEvaluator: 2, NonEvaluatorPenalty: ptr(MaxNonEvaluatorPenalty + 1)},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := BuildVotingConfiguration(uuid.New(), in, 3, DefaultQualityLevels())
			assert.True(t, errors.Is(err, ErrInvalidSanction), "got %v", err)
		})
	}
}

func TestBuildVotingConfiguration_QualityLevel(t *testing.T) {
	for _, tc := range []struct {
		level     string
		good, bad float64
	}{
		{"flexible", 0.6, 0.35},
		{"balanced", 0.7, 0.45},
		{"strict", 0.8, 0.55},
	} {
		t.Run("[VOT-02] "+tc.level+" stores the level and its default thresholds", func(t *testing.T) {
			cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 2, QualityLevel: ptr(tc.level)}, 3, DefaultQualityLevels())
			require.NoError(t, err)
			require.NotNil(t, cfg.QualityLevel)
			assert.Equal(t, QualityLevel(tc.level), *cfg.QualityLevel)
			assert.Equal(t, tc.good, cfg.QualityGoodThreshold)
			assert.Equal(t, tc.bad, cfg.QualityBadThreshold)
		})
	}

	t.Run("[VOT-02][779-AC-02] the level takes the thresholds the deploy has when the voting opens", func(t *testing.T) {
		levels := DefaultQualityLevels()
		levels.Strict = QualityThresholds{Good: 0.9, Bad: 0.5}
		cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: 2, QualityLevel: ptr("strict")}, 3, levels)
		require.NoError(t, err)
		assert.Equal(t, 0.9, cfg.QualityGoodThreshold)
		assert.Equal(t, 0.5, cfg.QualityBadThreshold)
	})
}

func TestDefaultQualityLevels(t *testing.T) {
	levels := DefaultQualityLevels()
	assert.Equal(t, QualityThresholds{Good: 0.6, Bad: 0.35}, levels.Flexible, "[VOT-02] flexible 0.6 and 0.35 (DEC-62)")
	assert.Equal(t, QualityThresholds{Good: 0.7, Bad: 0.45}, levels.Balanced, "[VOT-02] balanced 0.7 and 0.45 (DEC-37)")
	assert.Equal(t, QualityThresholds{Good: 0.8, Bad: 0.55}, levels.Strict, "[VOT-02] strict 0.8 and 0.55 (DEC-62)")
	assert.NoError(t, levels.Validate(), "[VOT-04] the default levels meet the rule")
	assert.Equal(t, []QualityLevel{QualityFlexible, QualityBalanced, QualityStrict}, QualityLevelOrder)
}

func TestQualityLevelsValidate(t *testing.T) {
	type pair struct {
		level QualityLevel
		which string
	}
	tests := []struct {
		name   string
		change func(*QualityLevels)
		want   []pair
	}{
		{"a good threshold above 1", func(l *QualityLevels) { l.Strict.Good = 1.05 }, []pair{{QualityStrict, "good"}}},
		{"a bad threshold below 0", func(l *QualityLevels) { l.Flexible.Bad = -0.1 }, []pair{{QualityFlexible, "bad"}}},
		{"good not above bad by 0.1", func(l *QualityLevels) { l.Balanced.Bad = 0.65 }, []pair{{QualityBalanced, "good"}, {QualityBalanced, "bad"}}},
		{"the balanced good threshold below the flexible one", func(l *QualityLevels) { l.Flexible.Good = 0.75 },
			[]pair{{QualityFlexible, "good"}, {QualityBalanced, "good"}}},
		{"the strict bad threshold below the balanced one", func(l *QualityLevels) { l.Strict.Bad = 0.4 },
			[]pair{{QualityBalanced, "bad"}, {QualityStrict, "bad"}}},
	}
	for _, tt := range tests {
		t.Run("[VOT-04] "+tt.name, func(t *testing.T) {
			levels := DefaultQualityLevels()
			tt.change(&levels)
			err := levels.Validate()
			var invalid *InvalidQualityLevelsError
			require.True(t, errors.As(err, &invalid), "got %v", err)
			var got []pair
			for _, th := range invalid.Thresholds {
				got = append(got, pair{th.Level, th.Which})
			}
			assert.Equal(t, tt.want, got)
			assert.NotEmpty(t, invalid.Reason)
		})
	}

	t.Run("[VOT-04] equal thresholds across levels and a gap of exactly 0.1 are accepted", func(t *testing.T) {
		levels := QualityLevels{
			Flexible: QualityThresholds{Good: 0.7, Bad: 0.45},
			Balanced: QualityThresholds{Good: 0.7, Bad: 0.45},
			Strict:   QualityThresholds{Good: 0.7, Bad: 0.6},
		}
		assert.NoError(t, levels.Validate())
	})
}
