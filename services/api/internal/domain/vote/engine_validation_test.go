package vote

import (
	"math"
	"math/rand"
	"os"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// The permanent validation of the voting engine (#660).
//
// It rebuilds the simulation of the audit of 18/11/2026 (DEC-35 to DEC-38) on the real engine:
// the regular assignment of GenerateAssignments (regularAssignment) and the whole calculation of
// CalculateModifiedBordaCount (MBC, Q, G′, sanctions), fed through the same in-memory
// repositories as the other unit tests. Only the evaluators are simulated.
//
// The model follows Merrifield & Saari (2009), «A simulated allocation process»: every proposal
// has a true place by merit, and an honest evaluator perceives it with an intrinsic uncertainty
// of a tenth of the table (the paper's 10 places in 100): she ranks her m proposals by
// true place + U(0, k/10), so she cannot tell apart proposals closer than that. The other
// behaviors are the paper's and the audit's: random order, exact reverse ("evil"), two
// strategists who rank to hurt their competitors (one puts every proposal she perceives better
// than her own at the bottom, best last; the other only the closest of them), and not completing
// the ranking (half of it saved, which the engine must discard).
//
// Every run is deterministic: one fixed seed per scenario, identifiers drawn from that seed too
// (proposals that share a place are listed by identifier, RES-02). Comparisons between behaviors use common random
// numbers: the same event, assignment and perceptions, only the behavior of one evaluator
// changes, so the difference measures the behavior and not the luck of the draw.
//
// The tolerances are the ones the engine meets with margin (DEC-47): #656 tightened the first ones
// (DEC-42) when Q started to be measured without the evaluator's own votes, ties to share their
// place and G to be computed again without the bad evaluators. A change of the engine that moves
// what it measures is reflected by editing the constants below, with RES-10 and RES-12.
//
// `go test ./internal/domain/vote/ -run TestEngineValidation` runs the light version that
// `make test` and the CI run. VOTE_SIMULATION=full runs the same properties with ten times the
// trials and logs every measured value (`-v` to see them).

type simBehavior int

const (
	simHonest simBehavior = iota
	simRandom
	simReverse
	simBuryRivals
	simBuryClosestRival
	simAbsent
)

// simEvent is one simulated event: k proposals, one per evaluator, all its randomness drawn up
// front so the same event can be replayed with different behaviors.
type simEvent struct {
	k, m        int
	eventID     uuid.UUID
	owners      []uuid.UUID // owners[e] is evaluator e
	attachments []uuid.UUID // attachments[e] is the proposal of evaluator e
	trueRank    []int       // trueRank[j]: 1 = best proposal by merit
	reviews     [][]int     // reviews[e]: the proposals evaluator e ranks, from the real assignment
	perceived   [][]float64 // perceived[e][i]: lower is better, for reviews[e][i]
	shuffled    [][]int     // shuffled[e]: a random order of 0..m-1, for a random evaluator
}

// simUncertainty is the intrinsic uncertainty of an honest evaluator, as a fraction of k.
const simUncertainty = 0.10

func newSimEvent(rng *rand.Rand, k, m int) *simEvent {
	ev := &simEvent{k: k, m: m, eventID: simUUID(rng)}
	ev.owners = make([]uuid.UUID, k)
	ev.attachments = make([]uuid.UUID, k)
	for e := range k {
		ev.owners[e] = simUUID(rng)
		ev.attachments[e] = simUUID(rng)
	}
	ev.trueRank = make([]int, k)
	for j, p := range rng.Perm(k) {
		ev.trueRank[j] = p + 1
	}
	own := make([]int, k)
	for e := range own {
		own[e] = e
	}
	ev.reviews = regularAssignment(own, m, rng)
	width := simUncertainty * float64(k)
	ev.perceived = make([][]float64, k)
	ev.shuffled = make([][]int, k)
	for e := range k {
		ev.perceived[e] = make([]float64, m)
		for i, j := range ev.reviews[e] {
			ev.perceived[e][i] = float64(ev.trueRank[j]) + width*rng.Float64()
		}
		ev.shuffled[e] = rng.Perm(m)
	}
	return ev
}

func simUUID(rng *rand.Rand) uuid.UUID {
	id, err := uuid.NewRandomFromReader(rng)
	if err != nil {
		panic(err)
	}
	return id
}

// ranking returns, for evaluator e behaving as b, the position (1..m) she gives to each of her
// proposals, in the order of reviews[e].
func (ev *simEvent) ranking(e int, b simBehavior) []int {
	m := ev.m
	order := make([]int, m) // order[p] = index in reviews[e] placed at position p+1
	for i := range order {
		order[i] = i
	}
	byPerception := func() {
		sort.SliceStable(order, func(a, b int) bool { return ev.perceived[e][order[a]] < ev.perceived[e][order[b]] })
	}
	switch b {
	case simHonest, simAbsent:
		byPerception()
	case simRandom:
		copy(order, ev.shuffled[e])
	case simReverse:
		byPerception()
		for a, z := 0, m-1; a < z; a, z = a+1, z-1 {
			order[a], order[z] = order[z], order[a]
		}
	case simBuryRivals:
		// She knows where her own proposal stands; the ones she perceives better are rivals.
		byPerception()
		own := float64(ev.trueRank[e])
		var others, rivals []int
		for _, i := range order {
			if ev.perceived[e][i] < own {
				rivals = append(rivals, i)
			} else {
				others = append(others, i)
			}
		}
		for a, z := 0, len(rivals)-1; a < z; a, z = a+1, z-1 {
			rivals[a], rivals[z] = rivals[z], rivals[a]
		}
		order = append(others, rivals...)
	case simBuryClosestRival:
		// Subtler: only the rival she perceives closest above her own proposal goes to the bottom.
		byPerception()
		own := float64(ev.trueRank[e])
		closest := -1
		for p, i := range order {
			if ev.perceived[e][i] < own {
				closest = p
			}
		}
		if closest >= 0 {
			moved := order[closest]
			order = append(append(append([]int{}, order[:closest]...), order[closest+1:]...), moved)
		}
	}
	positions := make([]int, m)
	for p, i := range order {
		positions[i] = p + 1
	}
	return positions
}

// run feeds the event to the real engine with every evaluator's behavior and returns the results.
// An absent evaluator leaves half of her ranking saved, which the engine must discard.
func (ev *simEvent) run(t testing.TB, behaviors []simBehavior, cfg *VotingConfiguration) *VotingResults {
	t.Helper()
	voteRepo := newFakeVoteRepository()
	attachmentRepo := newFakeAttachmentRepository()
	vs := NewVotingService(voteRepo, attachmentRepo, newFakeUserRepository())
	for e := range ev.k {
		attachmentRepo.add(ev.eventID, &fakeAttachment{id: ev.attachments[e], participantID: ev.owners[e], originalName: "p.pdf"})
	}
	for e := range ev.k {
		assigned := make([]uuid.UUID, ev.m)
		for i, j := range ev.reviews[e] {
			assigned[i] = ev.attachments[j]
		}
		a := NewAssignment(ev.eventID, ev.owners[e], assigned)
		cast := ev.m
		if behaviors[e] == simAbsent {
			cast = ev.m / 2
		} else {
			a.MarkCompleted()
		}
		voteRepo.assignments = append(voteRepo.assignments, a)
		positions := ev.ranking(e, behaviors[e])
		for i := range cast {
			voteRepo.votes = append(voteRepo.votes, &Vote{
				EventID: ev.eventID, AssignmentID: a.ID, VoterID: ev.owners[e],
				AttachmentID: assigned[i], RankPosition: positions[i],
			})
		}
	}
	c := *cfg
	c.EventID = ev.eventID
	results, err := vs.CalculateModifiedBordaCount(ev.eventID, &c)
	require.NoError(t, err)
	return results
}

// simConfig is the configuration an author gets by default for k and m (VOT-02, DEC-36 to DEC-38).
func simConfig(t testing.TB, k, m int, sanction string) *VotingConfiguration {
	t.Helper()
	cfg, err := BuildVotingConfiguration(uuid.New(), ConfigInput{AttachmentsPerEvaluator: m, NonEvaluatorSanction: &sanction}, k, DefaultQualityLevels())
	require.NoError(t, err)
	return cfg
}

func allBehaving(k int, b simBehavior) []simBehavior {
	out := make([]simBehavior, k)
	for i := range out {
		out[i] = b
	}
	return out
}

// mixedBehaviors is the paper's realistic mix: 85 % competent, 10 % random, 5 % evil, rounded to
// whole evaluators (at least one of each).
func mixedBehaviors(rng *rand.Rand, k int) []simBehavior {
	random := max(1, int(math.Round(0.10*float64(k))))
	reverse := max(1, int(math.Round(0.05*float64(k))))
	out := allBehaving(k, simHonest)
	for i, e := range rng.Perm(k) {
		switch {
		case i < random:
			out[e] = simRandom
		case i < random+reverse:
			out[e] = simReverse
		}
	}
	return out
}

// simTrials scales the number of trials: 1 in `make test`, 10 with VOTE_SIMULATION=full.
func simTrials(light int) int {
	if os.Getenv("VOTE_SIMULATION") == "full" {
		return 10 * light
	}
	return light
}

func adjustedRankOf(results *VotingResults, attachment uuid.UUID) (rank int, excluded bool) {
	for _, r := range results.AdjustedRanking {
		if r.AttachmentID == attachment {
			return r.AdjustedRank, r.Excluded
		}
	}
	return 0, false
}

// rankError returns the root mean square and the Spearman correlation between the true order of
// the proposals that have a place in the ranking and that place (G when adjusted is false, G′
// otherwise).
func (ev *simEvent) rankError(results *VotingResults, adjusted bool) (rms, spearman float64) {
	index := make(map[uuid.UUID]int, ev.k)
	for j, a := range ev.attachments {
		index[a] = j
	}
	type pair struct{ truth, place int }
	var pairs []pair
	ranking := results.GlobalRanking
	if adjusted {
		ranking = results.AdjustedRanking
	}
	for _, r := range ranking {
		place := r.GlobalRank
		if adjusted {
			place = r.AdjustedRank
		}
		if place == 0 {
			continue
		}
		pairs = append(pairs, pair{truth: ev.trueRank[index[r.AttachmentID]], place: place})
	}
	// True places among the proposals that are ranked, 1..len(pairs).
	sort.Slice(pairs, func(a, b int) bool { return pairs[a].truth < pairs[b].truth })
	var sq, d2 float64
	for i, p := range pairs {
		diff := float64(i + 1 - p.place)
		sq += diff * diff
		d2 += diff * diff
	}
	n := float64(len(pairs))
	return math.Sqrt(sq / n), 1 - 6*d2/(n*(n*n-1))
}

// ---------------------------------------------------------------------------
// Tolerances (DEC-47). The engine meets them with margin (see the comment at the top of the
// file); the full variant measures, with the engine of #656, up to 0.19 (honest), 0.21 (mixed,
// G) and 0.27 (mixed, G′) in units of k/√m, and with m = 8 random evaluators bad 76 % of the time
// and good 2 %, reversing ones always bad and honest ones bad 0.1 %.
// ---------------------------------------------------------------------------

const (
	// RES-10: root mean square of a proposal's place against its true place, in units of k/√m.
	// With every evaluator honest, half the deviation the audit measured (DEC-36)...
	simHonestRankErrorLimit = 0.2
	// ...and with the paper's mix of 10 % random and 5 % reversing evaluators, in G, whose bad
	// evaluators are discarded, and in G′, which moves each proposal by its author's quality.
	simMixedRankErrorLimitG         = 0.25
	simMixedRankErrorLimitGAdjusted = 0.3

	// RES-12, with m = 8 and the default thresholds (DEC-37).
	simRandomBadAtLeast  = 0.70
	simRandomGoodAtMost  = 0.03
	simReverseBadAtLeast = 0.95
	simHonestBadAtMost   = 0.01
	simClassificationM   = 8
)

type simScenario struct{ k, m int }

// simScenarios are the sizes the properties are checked on: the recommended m = 8 from small to
// the largest event (NFR-02), and an m below the recommended one, which the author may choose.
var simScenarios = []simScenario{{20, 8}, {30, 8}, {50, 8}, {100, 8}, {30, 5}}

// simLightTrials keeps `make test` fast: fewer trials for the largest event.
func simLightTrials(sc simScenario, base int) int {
	if sc.k >= 100 {
		return simTrials(max(base/3, 1))
	}
	return simTrials(base)
}

func simSeed(property int, sc simScenario) int64 {
	return int64(property*1_000_000 + sc.k*100 + sc.m)
}

func TestEngineValidation_RankingPrecision(t *testing.T) {
	t.Run("[RES-10][GAR-27] G and G′ stay within the expected deviation from the order by merit", func(t *testing.T) {
		for _, sc := range simScenarios {
			rng := rand.New(rand.NewSource(simSeed(1, sc)))
			cfg := simConfig(t, sc.k, sc.m, SanctionExclusion)
			trials := simLightTrials(sc, 9)
			var honestG, honestGp, mixedG, mixedGp float64
			for range trials {
				ev := newSimEvent(rng, sc.k, sc.m)
				honest := ev.run(t, allBehaving(sc.k, simHonest), cfg)
				g, _ := ev.rankError(honest, false)
				gp, _ := ev.rankError(honest, true)
				honestG += g
				honestGp += gp
				mixed := ev.run(t, mixedBehaviors(rng, sc.k), cfg)
				g, _ = ev.rankError(mixed, false)
				gp, _ = ev.rankError(mixed, true)
				mixedG += g
				mixedGp += gp
			}
			unit := float64(sc.k) / math.Sqrt(float64(sc.m))
			f := float64(trials)
			t.Logf("k=%d m=%d: honest rms G=%.3f G′=%.3f, mixed rms G=%.3f G′=%.3f (×k/√m)",
				sc.k, sc.m, honestG/f/unit, honestGp/f/unit, mixedG/f/unit, mixedGp/f/unit)
			require.LessOrEqual(t, honestG/f/unit, simHonestRankErrorLimit, "honest, G, k=%d m=%d", sc.k, sc.m)
			require.LessOrEqual(t, honestGp/f/unit, simHonestRankErrorLimit, "honest, G′, k=%d m=%d", sc.k, sc.m)
			require.LessOrEqual(t, mixedG/f/unit, simMixedRankErrorLimitG, "mixed, G, k=%d m=%d", sc.k, sc.m)
			require.LessOrEqual(t, mixedGp/f/unit, simMixedRankErrorLimitGAdjusted, "mixed, G′, k=%d m=%d", sc.k, sc.m)
		}
	})
}

func TestEngineValidation_EvaluatorClassification(t *testing.T) {
	t.Run("[RES-12][GAR-27] with m = 8 and the default thresholds, Q tells random, reversing and honest evaluators apart", func(t *testing.T) {
		type tally struct{ n, bad, good int }
		counts := map[simBehavior]*tally{simHonest: {}, simRandom: {}, simReverse: {}}
		for _, k := range []int{20, 30, 50, 100} {
			sc := simScenario{k, simClassificationM}
			rng := rand.New(rand.NewSource(simSeed(2, sc)))
			cfg := simConfig(t, k, sc.m, SanctionExclusion)
			require.Equal(t, DefaultQualityGoodThreshold, cfg.QualityGoodThreshold)
			require.Equal(t, DefaultQualityBadThreshold, cfg.QualityBadThreshold)
			for range simLightTrials(sc, 24) {
				ev := newSimEvent(rng, k, sc.m)
				behaviors := mixedBehaviors(rng, k)
				results := ev.run(t, behaviors, cfg)
				for e, b := range behaviors {
					q, ok := results.ParticipantQualities[ev.owners[e].String()]
					require.True(t, ok, "every evaluator who completed the ranking has a Q")
					c := counts[b]
					c.n++
					if q <= cfg.QualityBadThreshold {
						c.bad++
					}
					if q >= cfg.QualityGoodThreshold {
						c.good++
					}
				}
			}
		}
		rate := func(b simBehavior, x int) float64 { return float64(x) / float64(counts[b].n) }
		t.Logf("random: bad %.3f good %.3f (%d); reverse: bad %.3f (%d); honest: bad %.3f good %.3f (%d)",
			rate(simRandom, counts[simRandom].bad), rate(simRandom, counts[simRandom].good), counts[simRandom].n,
			rate(simReverse, counts[simReverse].bad), counts[simReverse].n,
			rate(simHonest, counts[simHonest].bad), rate(simHonest, counts[simHonest].good), counts[simHonest].n)
		require.GreaterOrEqual(t, rate(simRandom, counts[simRandom].bad), simRandomBadAtLeast)
		require.LessOrEqual(t, rate(simRandom, counts[simRandom].good), simRandomGoodAtMost)
		require.GreaterOrEqual(t, rate(simReverse, counts[simReverse].bad), simReverseBadAtLeast)
		require.LessOrEqual(t, rate(simHonest, counts[simHonest].bad), simHonestBadAtMost)
	})
}

// simOwnPlaces replays the same event with evaluator s behaving as each of the given behaviors,
// everyone else as in base, and returns the place of s's proposal in G′ for each (0 if excluded).
func simOwnPlaces(t *testing.T, ev *simEvent, base []simBehavior, s int, cfg *VotingConfiguration, behaviors ...simBehavior) []int {
	t.Helper()
	places := make([]int, len(behaviors))
	for i, b := range behaviors {
		run := append([]simBehavior{}, base...)
		run[s] = b
		places[i], _ = adjustedRankOf(ev.run(t, run, cfg), ev.attachments[s])
	}
	return places
}

func TestEngineValidation_CheatingDoesNotPay(t *testing.T) {
	t.Run("[RES-11][GAR-27] ranking to hurt competitors does not improve the cheater's own place in G′ on average", func(t *testing.T) {
		strategies := []simBehavior{simReverse, simBuryRivals, simBuryClosestRival}
		names := map[simBehavior]string{simReverse: "reverse", simBuryRivals: "bury rivals", simBuryClosestRival: "bury the closest rival"}
		for _, sc := range simScenarios {
			rng := rand.New(rand.NewSource(simSeed(3, sc)))
			cfg := simConfig(t, sc.k, sc.m, SanctionExclusion)
			trials := simLightTrials(sc, 24)
			sums := make([]float64, len(strategies)+1)
			for range trials {
				ev := newSimEvent(rng, sc.k, sc.m)
				base := mixedBehaviors(rng, sc.k)
				s := rng.Intn(sc.k)
				places := simOwnPlaces(t, ev, base, s, cfg, append([]simBehavior{simHonest}, strategies...)...)
				for i, p := range places {
					sums[i] += float64(p)
				}
			}
			honest := sums[0] / float64(trials)
			for i, b := range strategies {
				cheating := sums[i+1] / float64(trials)
				t.Logf("k=%d m=%d %s: mean place in G′ %.2f, honest %.2f", sc.k, sc.m, names[b], cheating, honest)
				require.GreaterOrEqual(t, cheating, honest, "%s pays off with k=%d m=%d", names[b], sc.k, sc.m)
			}
		}
	})
}

func TestEngineValidation_NotEvaluatingCostsMoreThanEvaluatingBadly(t *testing.T) {
	t.Run("[RES-13][GAR-27] under exclusion the non-evaluator's proposal leaves G′, and under the default penalty it ends below a bad evaluator's", func(t *testing.T) {
		for _, sc := range simScenarios {
			rng := rand.New(rand.NewSource(simSeed(4, sc)))
			exclusion := simConfig(t, sc.k, sc.m, SanctionExclusion)
			penalty := simConfig(t, sc.k, sc.m, SanctionPenalty)
			require.Equal(t, DefaultNonEvaluatorPenaltyFor(penalty.AdjustmentMagnitude), penalty.NonEvaluatorPenalty)
			require.Greater(t, penalty.NonEvaluatorPenalty, penalty.AdjustmentMagnitude)
			trials := simLightTrials(sc, 15)
			var sumBad, sumAbsent float64
			for range trials {
				ev := newSimEvent(rng, sc.k, sc.m)
				base := mixedBehaviors(rng, sc.k)
				s := rng.Intn(sc.k)

				run := append([]simBehavior{}, base...)
				run[s] = simAbsent
				results := ev.run(t, run, exclusion)
				place, excluded := adjustedRankOf(results, ev.attachments[s])
				require.True(t, excluded, "k=%d m=%d: the non-evaluator's proposal is excluded", sc.k, sc.m)
				require.Zero(t, place)
				_, hasQ := results.ParticipantQualities[ev.owners[s].String()]
				require.False(t, hasQ, "a non-evaluator gets no Q: her partial votes are discarded")

				places := simOwnPlaces(t, ev, base, s, penalty, simReverse, simAbsent)
				bad, absent := places[0], places[1]
				require.GreaterOrEqual(t, absent, bad, "k=%d m=%d: not evaluating left the proposal above evaluating badly", sc.k, sc.m)
				sumBad += float64(bad)
				sumAbsent += float64(absent)
			}
			t.Logf("k=%d m=%d penalty %d: mean place in G′ absent %.2f, reversed %.2f", sc.k, sc.m, penalty.NonEvaluatorPenalty, sumAbsent/float64(trials), sumBad/float64(trials))
			require.Greater(t, sumAbsent, sumBad, "k=%d m=%d", sc.k, sc.m)
		}
	})
}

func TestEngineValidation_IsDeterministic(t *testing.T) {
	t.Run("[660-AC-02][GAR-27] the same seed gives the same results", func(t *testing.T) {
		replay := func() *VotingResults {
			rng := rand.New(rand.NewSource(42))
			ev := newSimEvent(rng, 30, 8)
			return ev.run(t, mixedBehaviors(rng, 30), simConfig(t, 30, 8, SanctionPenalty))
		}
		a, b := replay(), replay()
		require.Equal(t, a.GlobalRanking, b.GlobalRanking)
		require.Equal(t, a.AdjustedRanking, b.AdjustedRanking)
		require.Equal(t, a.ParticipantQualities, b.ParticipantQualities)
	})
}
