package vote

import (
	"math/rand"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ids(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.New()
	}
	return out
}

// conflictEvent is an event of k proposals where the evaluator owns proposals[0] and was assigned
// proposals[1..m]; every proposal has m evaluators, as right after opening the voting.
func conflictEvent(k, m int) (ConflictInput, []uuid.UUID) {
	proposals := ids(k)
	evaluators := make(map[uuid.UUID]int, k)
	for _, p := range proposals {
		evaluators[p] = m
	}
	return ConflictInput{
		Assigned:   append([]uuid.UUID{}, proposals[1:m+1]...),
		M:          m,
		Own:        proposals[0],
		Evaluators: evaluators,
		Conflicted: proposals[2],
	}, proposals
}

func TestConflictLimit(t *testing.T) {
	t.Run("[VOT-15][INV-16] the limit is max(1, ⌊m/4⌋)", func(t *testing.T) {
		for m, want := range map[int]int{2: 1, 3: 1, 4: 1, 7: 1, 8: 2, 11: 2, 12: 3, 50: 12} {
			assert.Equal(t, want, ConflictLimit(m), "m=%d", m)
		}
	})
}

func TestPlanConflict(t *testing.T) {
	t.Run("[VOT-15][VOT-16] the replacement takes the conflicted proposal's place and is one of those with the fewest evaluators", func(t *testing.T) {
		in, proposals := conflictEvent(30, 8)
		// proposals[20] and proposals[21] have fewer evaluators than the rest.
		in.Evaluators[proposals[20]] = 7
		in.Evaluators[proposals[21]] = 7
		for seed := range int64(20) {
			plan, err := PlanConflict(in, rand.New(rand.NewSource(seed)))
			require.NoError(t, err)
			require.NotNil(t, plan.Replacement)
			assert.Contains(t, []uuid.UUID{proposals[20], proposals[21]}, *plan.Replacement)
			require.Len(t, plan.Assigned, 8)
			assert.Equal(t, *plan.Replacement, plan.Assigned[1], "Propuesta 2 is now the replacement")
			assert.NotContains(t, plan.Assigned, in.Conflicted)
			for i, id := range in.Assigned {
				if i != 1 {
					assert.Equal(t, id, plan.Assigned[i], "the other proposals keep their number")
				}
			}
		}
	})

	t.Run("[VOT-15] the replacement is never the evaluator's own, one already assigned or one already declared", func(t *testing.T) {
		in, proposals := conflictEvent(12, 8)
		// Outside the assignment there are proposals[9], [10] and [11]; [9] was declared before
		// (its replacement is in the assignment) and the own proposal has the fewest evaluators.
		in.Declared = []uuid.UUID{proposals[9]}
		in.Evaluators[proposals[0]] = 1
		in.Evaluators[proposals[9]] = 1
		in.Evaluators[proposals[3]] = 1
		in.Evaluators[proposals[11]] = 9
		plan, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.NoError(t, err)
		require.NotNil(t, plan.Replacement)
		assert.Equal(t, proposals[10], *plan.Replacement)
	})

	t.Run("[VOT-15][VOT-16] without a replacement the proposal leaves and the evaluator keeps one fewer; the later ones move up a number", func(t *testing.T) {
		in, proposals := conflictEvent(4, 3) // m = k − 1: everything else is already assigned
		plan, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.NoError(t, err)
		assert.Nil(t, plan.Replacement)
		assert.Equal(t, []uuid.UUID{proposals[1], proposals[3]}, plan.Assigned)
	})

	t.Run("[VOT-E23][INV-16] the evaluator who reached the limit cannot declare another", func(t *testing.T) {
		in, proposals := conflictEvent(30, 8)
		in.Declared = []uuid.UUID{proposals[20], proposals[21]}
		_, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictLimitReached)
	})

	t.Run("[VOT-E24][INV-16] once the ranking is submitted no conflict can be declared", func(t *testing.T) {
		in, _ := conflictEvent(30, 8)
		in.Completed = true
		_, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrRankingAlreadySubmitted)
	})

	t.Run("[VOT-E25] a proposal outside the assignment, or already declared, is refused", func(t *testing.T) {
		in, proposals := conflictEvent(30, 8)
		in.Conflicted = proposals[20]
		_, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictNotAssigned)

		in.Conflicted = proposals[0]
		_, err = PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictNotAssigned, "the own proposal is never assigned")
	})

	t.Run("[VOT-E26] without a replacement, it is refused if the evaluator would keep a single proposal", func(t *testing.T) {
		in, _ := conflictEvent(3, 2) // k = 3, m = 2: nothing to replace with
		_, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictNotAllowed)
	})

	t.Run("[VOT-E26] it is refused if the conflicted proposal would be left without evaluators", func(t *testing.T) {
		in, proposals := conflictEvent(30, 8)
		in.Evaluators[proposals[2]] = 1
		_, err := PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictNotAllowed)

		in, proposals = conflictEvent(4, 3)
		in.Evaluators[proposals[2]] = 1
		_, err = PlanConflict(in, rand.New(rand.NewSource(1)))
		require.ErrorIs(t, err, ErrConflictNotAllowed)
	})
}

func TestDraftAfterConflict(t *testing.T) {
	a, b, c, r := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	draft := DraftRankings{{AttachmentID: c, Rank: 1}, {AttachmentID: a, Rank: 2}, {AttachmentID: b, Rank: 3}}

	t.Run("[VOT-16] the draft drops the conflicted proposal and adds the replacement last", func(t *testing.T) {
		got := DraftAfterConflict(draft, a, &r)
		assert.Equal(t, DraftRankings{{AttachmentID: c, Rank: 1}, {AttachmentID: b, Rank: 2}, {AttachmentID: r, Rank: 3}}, got)
	})

	t.Run("[VOT-16] without a replacement the draft only drops the conflicted proposal", func(t *testing.T) {
		got := DraftAfterConflict(draft, c, nil)
		assert.Equal(t, DraftRankings{{AttachmentID: a, Rank: 1}, {AttachmentID: b, Rank: 2}}, got)
	})

	t.Run("[VOT-16] an empty draft stays empty", func(t *testing.T) {
		assert.Empty(t, DraftAfterConflict(DraftRankings{}, a, &r))
	})
}
