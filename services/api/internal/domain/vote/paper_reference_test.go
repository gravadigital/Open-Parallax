package vote

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Reference cases of Merrifield & Saari (2009), «Telescope time without tears», computed by hand
// and asserted exactly on the real engine (#660). Each comment carries the hand calculation.
//
// MBC: in each sub-list the points count down from m − 1 to 0, and a proposal's score is its
// points over (votes received)·(m − 1), from 0 to 1 (RES-02). Q = 1 − Σ|rank given − relative
// rank in G| / ⌊m²/2⌋ (RES-03). G′ moves a good evaluator's proposal n places up and a bad one's n
// down, relative to the neutral ones; a non-evaluator's proposal is excluded or penalized (RES-04).

// paperEvent is a four-proposal event where everyone ranks the other three (k = 4, m = 3):
// evaluator i owns proposal i; the names a, b, c, d own A, B, C, D.
type paperEvent struct {
	vs          *VotingService
	voteRepo    *fakeVoteRepository
	eventID     uuid.UUID
	owners      [4]uuid.UUID
	attachments [4]uuid.UUID
}

const (
	pA = iota
	pB
	pC
	pD
)

func newPaperEvent() *paperEvent {
	vs, voteRepo, attachmentRepo, _ := newTestService()
	p := &paperEvent{vs: vs, voteRepo: voteRepo, eventID: uuid.New()}
	for i := range 4 {
		p.owners[i] = uuid.New()
		p.attachments[i] = uuid.New()
		attachmentRepo.add(p.eventID, &fakeAttachment{id: p.attachments[i], participantID: p.owners[i], originalName: "p.pdf"})
	}
	return p
}

// rank saves evaluator e's ranking of the given proposals, best first; complete marks whether
// she finished it (an unfinished one only saves the first vote).
func (p *paperEvent) rank(e int, complete bool, best ...int) {
	assigned := make([]uuid.UUID, len(best))
	for i, j := range best {
		assigned[i] = p.attachments[j]
	}
	a := addAssignment(p.voteRepo, p.eventID, p.owners[e], assigned, complete)
	cast := len(best)
	if !complete {
		cast = 1
	}
	for i := range cast {
		p.voteRepo.votes = append(p.voteRepo.votes, &Vote{
			ID: uuid.New(), EventID: p.eventID, AssignmentID: a.ID, VoterID: p.owners[e],
			AttachmentID: assigned[i], RankPosition: i + 1,
		})
	}
}

func (p *paperEvent) calculate(t *testing.T, cfg *VotingConfiguration) *VotingResults {
	t.Helper()
	cfg.EventID = p.eventID
	results, err := p.vs.CalculateModifiedBordaCount(p.eventID, cfg)
	require.NoError(t, err)
	return results
}

func (p *paperEvent) order(ranking []AttachmentResult, adjusted bool) []int {
	index := map[uuid.UUID]int{}
	for i, a := range p.attachments {
		index[a] = i
	}
	var out []int
	for _, r := range ranking {
		if adjusted && !r.HasAdjustedPosition() {
			continue
		}
		out = append(out, index[r.AttachmentID])
	}
	return out
}

func paperConfig(good, bad float64, n int) *VotingConfiguration {
	cfg := defaultConfig(uuid.Nil, 3)
	cfg.QualityGoodThreshold = good
	cfg.QualityBadThreshold = bad
	cfg.AdjustmentMagnitude = n
	return cfg
}

// The four complete rankings of the main case:
//
//	a ranks B, C, D   b ranks A, C, D   c ranks A, B, D   d ranks C, A, B
//
// Points (m − position, m = 3): A = 2 (b) + 2 (c) + 1 (d) = 5; B = 2 (a) + 1 (c) + 0 (d) = 3;
// C = 1 (a) + 1 (b) + 2 (d) = 4; D = 0. Over 3 votes · (m − 1) = 6: MBC A = 5/6, C = 4/6,
// B = 3/6, D = 0, so G = A, C, B, D.
//
// Q, with ⌊m²/2⌋ = 4: a's B, C, D stand C, B, D in G; she gave B 1, C 2, D 3: deviation
// 1 + 1 + 0 = 2, Q = 0.5. b's A, C, D stand A, C, D: as she ranked them, Q = 1. c's A, B, D stand
// A, B, D: Q = 1. d's A, B, C stand A, C, B; she gave C 1, A 2, B 3: deviation 1 + 1 + 0 = 2, Q = 0.5.
func paperMainCase() *paperEvent {
	p := newPaperEvent()
	p.rank(0, true, pB, pC, pD)
	p.rank(1, true, pA, pC, pD)
	p.rank(2, true, pA, pB, pD)
	p.rank(3, true, pC, pA, pB)
	return p
}

func TestPaperReferenceCases(t *testing.T) {
	t.Run("[660-AC-01][RES-02] the paper's Borda count: one voter ranking A, B, C gives them 2, 1 and 0 points", func(t *testing.T) {
		// The paper's example is one sub-list of three (m = 3), which needs a fourth proposal: d
		// ranks A, B, C and is the only one who completes her ranking, so each of A, B, C has one
		// valid vote and MBC = points / (1 · 2); D has none.
		p := newPaperEvent()
		p.rank(3, true, pA, pB, pC)
		p.rank(0, false, pB, pC, pD)
		p.rank(1, false, pA, pC, pD)
		p.rank(2, false, pA, pB, pD)

		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		byID := byAttachment(results.GlobalRanking)
		assert.InDelta(t, 1.0, byID[p.attachments[pA]].MBCScore, 1e-12, "A: 2 points / 2")
		assert.InDelta(t, 0.5, byID[p.attachments[pB]].MBCScore, 1e-12, "B: 1 point / 2")
		assert.InDelta(t, 0.0, byID[p.attachments[pC]].MBCScore, 1e-12, "C: 0 points / 2")
		assert.True(t, byID[p.attachments[pD]].Unevaluated, "D received no valid vote")
		assert.Equal(t, []int{pA, pB, pC, pD}, p.order(results.GlobalRanking, false))
	})

	t.Run("[660-AC-01][RES-02] MBC and G of the main case", func(t *testing.T) {
		p := paperMainCase()
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		byID := byAttachment(results.GlobalRanking)
		assert.InDelta(t, 5.0/6, byID[p.attachments[pA]].MBCScore, 1e-12)
		assert.InDelta(t, 3.0/6, byID[p.attachments[pB]].MBCScore, 1e-12)
		assert.InDelta(t, 4.0/6, byID[p.attachments[pC]].MBCScore, 1e-12)
		assert.InDelta(t, 0.0, byID[p.attachments[pD]].MBCScore, 1e-12)
		assert.Equal(t, []int{pA, pC, pB, pD}, p.order(results.GlobalRanking, false))
		assert.Equal(t, 12, results.TotalVotes)
	})

	t.Run("[660-AC-01][RES-03] Q of the main case", func(t *testing.T) {
		p := paperMainCase()
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		q := results.ParticipantQualities
		assert.InDelta(t, 0.5, q[p.owners[pA].String()], 1e-12)
		assert.InDelta(t, 1.0, q[p.owners[pB].String()], 1e-12)
		assert.InDelta(t, 1.0, q[p.owners[pC].String()], 1e-12)
		assert.InDelta(t, 0.5, q[p.owners[pD].String()], 1e-12)
	})

	t.Run("[660-AC-01][RES-04] G′ of the main case with the default thresholds: the good evaluators move up past the neutral ones", func(t *testing.T) {
		// Good ≥ 0.7: b and c; a and d (0.5) are neutral. n = 1. Keys (place in G − shift):
		// A 1 − 0 = 1, C 2 − 1 = 1 (moving up goes first), B 3 − 1 = 2, D 4. G′ = C, A, B, D.
		p := paperMainCase()
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		assert.Equal(t, []int{pC, pA, pB, pD}, p.order(results.AdjustedRanking, true))
		byID := byAttachment(results.AdjustedRanking)
		assert.Equal(t, 1, byID[p.attachments[pC]].Adjustment)
		assert.Equal(t, AdjustmentGoodEvaluator, byID[p.attachments[pC]].AdjustmentReason)
		assert.Zero(t, byID[p.attachments[pA]].Adjustment)
	})

	t.Run("[660-AC-01][RES-04] G′ of the main case with thresholds 0.9 and 0.5: good ones up, bad ones down", func(t *testing.T) {
		// Good ≥ 0.9: b and c; bad ≤ 0.5: a and d. n = 1. Keys: A 1 + 1 = 2 (down), C 2 − 1 = 1,
		// B 3 − 1 = 2 (up, before A on the same key), D 4 + 1 = 5. G′ = C, B, A, D.
		p := paperMainCase()
		results := p.calculate(t, paperConfig(0.9, 0.5, 1))

		assert.Equal(t, []int{pC, pB, pA, pD}, p.order(results.AdjustedRanking, true))
		byID := byAttachment(results.AdjustedRanking)
		assert.Equal(t, -1, byID[p.attachments[pA]].Adjustment)
		assert.Equal(t, AdjustmentBadEvaluator, byID[p.attachments[pA]].AdjustmentReason)
	})

	// The case of a non-evaluator: everyone ranks D first and d does not finish her ranking.
	//
	//	a ranks D, B, C   b ranks D, A, C   c ranks D, A, B   d leaves only one vote
	//
	// d's vote is discarded. D = 2 + 2 + 2 = 6 over 3 · 2: MBC 1; A = 1 (b) + 1 (c) = 2 over
	// 2 · 2: 0.5; B = 1 (a) + 0 (c) = 1 over 4: 0.25; C = 0. G = D, A, B, C. Every evaluator ranked
	// her three as G does: Q = 1 for a, b and c, and d gets no Q.
	nonEvaluatorCase := func() *paperEvent {
		p := newPaperEvent()
		p.rank(0, true, pD, pB, pC)
		p.rank(1, true, pD, pA, pC)
		p.rank(2, true, pD, pA, pB)
		p.rank(3, false, pA, pB, pC)
		return p
	}

	t.Run("[660-AC-01][RES-03] a non-evaluator's votes are discarded and she gets no Q", func(t *testing.T) {
		p := nonEvaluatorCase()
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		byID := byAttachment(results.GlobalRanking)
		assert.InDelta(t, 1.0, byID[p.attachments[pD]].MBCScore, 1e-12)
		assert.InDelta(t, 0.5, byID[p.attachments[pA]].MBCScore, 1e-12)
		assert.InDelta(t, 0.25, byID[p.attachments[pB]].MBCScore, 1e-12)
		assert.InDelta(t, 0.0, byID[p.attachments[pC]].MBCScore, 1e-12)
		assert.Equal(t, []int{pD, pA, pB, pC}, p.order(results.GlobalRanking, false))
		for _, e := range []int{pA, pB, pC} {
			assert.InDelta(t, 1.0, results.ParticipantQualities[p.owners[e].String()], 1e-12)
		}
		_, hasQ := results.ParticipantQualities[p.owners[pD].String()]
		assert.False(t, hasQ)
	})

	t.Run("[660-AC-01][RES-04] the paper's sanction: the non-evaluator's proposal is removed from G′ even when it leads G", func(t *testing.T) {
		// a, b and c are good and all move up 1: no change among them. G′ = A, B, C; D excluded.
		p := nonEvaluatorCase()
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))

		assert.Equal(t, []int{pA, pB, pC}, p.order(results.AdjustedRanking, true))
		d := byAttachment(results.AdjustedRanking)[p.attachments[pD]]
		assert.True(t, d.Excluded)
		assert.Zero(t, d.AdjustedRank)
		assert.Equal(t, 1, d.GlobalRank, "its place in G is kept")
	})

	t.Run("[660-AC-01][RES-04] the penalty instead: D drops its penalty places relative to the others", func(t *testing.T) {
		// Penalty 1: keys D 1 + 1 = 2 (down), A 2 − 1 = 1, B 3 − 1 = 2 (up, before D), C 4 − 1 = 3.
		// G′ = A, B, D, C. With the default penalty, max(10, 2n) = 10, D ends last: A, B, C, D.
		p := nonEvaluatorCase()
		cfg := paperConfig(0.7, 0.45, 1)
		cfg.NonEvaluatorSanction = SanctionPenalty
		cfg.NonEvaluatorPenalty = 1
		assert.Equal(t, []int{pA, pB, pD, pC}, p.order(p.calculate(t, cfg).AdjustedRanking, true))

		cfg.NonEvaluatorPenalty = DefaultNonEvaluatorPenaltyFor(1)
		results := p.calculate(t, cfg)
		assert.Equal(t, []int{pA, pB, pC, pD}, p.order(results.AdjustedRanking, true))
		assert.Equal(t, -10, byAttachment(results.AdjustedRanking)[p.attachments[pD]].Adjustment)
	})

	t.Run("[660-AC-01][RES-03] the paper's perfect and evil assessors score Q = 1 and Q = 0", func(t *testing.T) {
		// RES-03's example: with m = 3, ⌊9/2⌋ = 4. Against a G that orders the three X, Y, Z, the
		// perfect assessor ranks X, Y, Z (deviation 0, Q = 1) and the evil one Z, Y, X
		// (deviation 2 + 0 + 2 = 4, Q = 0). In a whole event of four the evil one's own votes pull
		// G toward her, so this is measured against a given G, as the paper defines it.
		vs, voteRepo, _, _ := newTestService()
		eventID := uuid.New()
		proposals := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
		global := make([]AttachmentResult, 3)
		for i, a := range proposals {
			global[i] = AttachmentResult{AttachmentID: a, GlobalRank: i + 1}
		}
		perfect, evil := uuid.New(), uuid.New()
		for i, a := range proposals {
			voteRepo.votes = append(voteRepo.votes,
				&Vote{ID: uuid.New(), EventID: eventID, VoterID: perfect, AttachmentID: a, RankPosition: i + 1},
				&Vote{ID: uuid.New(), EventID: eventID, VoterID: evil, AttachmentID: a, RankPosition: 3 - i})
		}
		addAssignment(voteRepo, eventID, perfect, proposals, true)
		addAssignment(voteRepo, eventID, evil, proposals, true)

		q, err := vs.calculateParticipantQualities(eventID, voteRepo.assignments, global, 3)
		require.NoError(t, err)
		assert.InDelta(t, 1.0, q[perfect.String()], 1e-12)
		assert.InDelta(t, 0.0, q[evil.String()], 1e-12)
	})

	t.Run("[660-AC-01][RES-02] RES-02's example: positions 1, 1 and 2 with m = 3 give MBC 5/6", func(t *testing.T) {
		// (2 + 2 + 1) points over 3 votes · (3 − 1) = 6.
		p := paperMainCase() // A got positions 1 (b), 1 (c) and 2 (d)
		results := p.calculate(t, paperConfig(0.7, 0.45, 1))
		assert.InDelta(t, 5.0/6, byAttachment(results.GlobalRanking)[p.attachments[pA]].MBCScore, 1e-12)
	})

	t.Run("[660-AC-01][RES-04] RES-04's example of a tie in G′: moving up goes before not moving, which goes before moving down", func(t *testing.T) {
		// n = 1; the 1st in G moves down (key 2) and the 3rd moves up (key 2). With the 2nd moving
		// up too (key 1), G′ = 2nd, 3rd, 1st; with the 2nd neutral (key 2), G′ = 3rd, 2nd, 1st.
		vs, _, _, _ := newTestService()
		cfg := paperConfig(0.7, 0.45, 1)
		for _, tc := range []struct {
			second float64
			want   [3]int // G′ place of the 1st, 2nd and 3rd in G
		}{{0.8, [3]int{3, 1, 2}}, {0.6, [3]int{3, 2, 1}}} {
			results, qualities := incentiveTable(3)
			qualities[results[0].ParticipantID.String()] = 0.2
			qualities[results[1].ParticipantID.String()] = tc.second
			qualities[results[2].ParticipantID.String()] = 0.8

			adjusted := vs.applyIncentiveSystem(results, qualities, nil, cfg)

			for i, want := range tc.want {
				assert.Equal(t, want, positionOf(adjusted, results[i].AttachmentID), "2nd with Q=%v, %d in G", tc.second, i+1)
			}
		}
	})

	t.Run("[660-AC-01][RES-04] RES-04's example: with n = 3, the 5th in G of an evaluator with Q = 0.8 ends 2nd in G′", func(t *testing.T) {
		// 30 proposals and m = 8 give n = 3 (DEC-36); everyone else is neutral.
		vs, _, _, _ := newTestService()
		cfg := paperConfig(DefaultQualityGoodThreshold, DefaultQualityBadThreshold, RecommendedAdjustmentMagnitude(30, 8))
		require.Equal(t, 3, cfg.AdjustmentMagnitude)
		results, qualities := incentiveTable(30)
		for owner := range qualities {
			qualities[owner] = 0.6 // neutral between 0.45 and 0.7
		}
		qualities[results[4].ParticipantID.String()] = 0.8

		adjusted := vs.applyIncentiveSystem(results, qualities, nil, cfg)

		assert.Equal(t, 2, positionOf(adjusted, results[4].AttachmentID))
	})
}
