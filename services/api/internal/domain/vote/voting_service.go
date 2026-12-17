package vote

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"sort"
	"time"

	"github.com/google/uuid"
)

// VotingService implements the distributed voting system
type VotingService struct {
	voteRepo       VoteRepository
	attachmentRepo AttachmentRepository
	userRepo       UserRepository
}

func NewVotingService(voteRepo VoteRepository, attachmentRepo AttachmentRepository, userRepo UserRepository) *VotingService {
	return &VotingService{
		voteRepo:       voteRepo,
		attachmentRepo: attachmentRepo,
		userRepo:       userRepo,
	}
}

// GenerateAssignments implements the assignment algorithm A: P → 2^F.
//
// The assignment is regular: every evaluator reviews exactly m proposals and every proposal is
// reviewed by exactly m evaluators, never by its own author. With a fixed number of reviews per
// proposal, the average of the code and the sum of Merrifield & Saari (2009) give the same MBC,
// and no proposal is ranked on fewer opinions than the rest by chance.
//
// It requires that participants[i] are exactly the owners of the proposals, one each, which is
// how the voting stage opens: the evaluators are the participants who uploaded a proposal.
func (vs *VotingService) GenerateAssignments(eventID uuid.UUID, participants []uuid.UUID, attachments []uuid.UUID, config *VotingConfiguration) ([]*Assignment, error) {
	n := len(participants)
	k := len(attachments)
	m := config.AttachmentsPerEvaluator

	minM, maxPossibleM, _ := VotingBounds(k)

	if m > maxPossibleM {
		return nil, fmt.Errorf("attachments per evaluator (m=%d) cannot exceed %d (conflict of interest prevents evaluating own files)", m, maxPossibleM)
	}

	if m < minM {
		return nil, fmt.Errorf("minimum attachments per evaluator is %d for %d total attachments (max possible: %d)", minM, k, maxPossibleM)
	}

	if n != k {
		return nil, fmt.Errorf("a regular assignment needs one evaluator per proposal: %d evaluators, %d proposals", n, k)
	}

	// ownProposal[e] is the index of the proposal written by evaluator e.
	evaluatorIndex := make(map[uuid.UUID]int, n)
	for i, p := range participants {
		if _, dup := evaluatorIndex[p]; dup {
			return nil, fmt.Errorf("participant %s appears twice among the evaluators", p)
		}
		evaluatorIndex[p] = i
	}
	ownProposal := make([]int, n)
	for i := range ownProposal {
		ownProposal[i] = -1
	}
	for j, attachmentID := range attachments {
		attachment, err := vs.attachmentRepo.GetByID(attachmentID.String())
		if err != nil {
			return nil, fmt.Errorf("failed to get attachment %s: %w", attachmentID, err)
		}
		e, ok := evaluatorIndex[attachment.GetParticipantID()]
		if !ok {
			return nil, fmt.Errorf("the author of attachment %s is not among the evaluators", attachmentID)
		}
		if ownProposal[e] != -1 {
			return nil, fmt.Errorf("participant %s has more than one proposal", participants[e])
		}
		ownProposal[e] = j
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	reviews := regularAssignment(ownProposal, m, rng)

	assignments := make([]*Assignment, n)
	for e := range n {
		assigned := make([]uuid.UUID, len(reviews[e]))
		for i, j := range reviews[e] {
			assigned[i] = attachments[j]
		}
		assignments[e] = NewAssignment(eventID, participants[e], assigned)
	}
	return assignments, nil
}

// regularAssignment returns, for each evaluator e, the indices of the m proposals they review.
// ownProposal[e] is the proposal written by e, and it is a bijection over 0..n-1, with 1 ≤ m < n.
//
// It starts from a circular arrangement in random order, where each evaluator reviews the
// proposals of the next m evaluators in the circle: that is regular by construction (the
// proposal of the evaluator at position t is reviewed by the m evaluators before it) and never
// includes one's own. Then random switches mix it: two reviews (a→x, b→y) become (a→y, b→x)
// when neither evaluator ends up with their own proposal or a repeated one. A switch keeps
// every evaluator at m reviews and every proposal at m reviewers, so the result stays regular
// while losing the "neighbours in the circle" structure. Each evaluator's list is shuffled at
// the end, so the order they see says nothing.
func regularAssignment(ownProposal []int, m int, rng *rand.Rand) [][]int {
	n := len(ownProposal)
	circle := rng.Perm(n)

	reviews := make([][]int, n)
	has := make([]map[int]bool, n)
	for pos, e := range circle {
		has[e] = make(map[int]bool, m)
		for d := 1; d <= m; d++ {
			j := ownProposal[circle[(pos+d)%n]]
			reviews[e] = append(reviews[e], j)
			has[e][j] = true
		}
	}

	switches := 20 * n * m
	for range switches {
		a, b := rng.Intn(n), rng.Intn(n)
		if a == b {
			continue
		}
		ia, ib := rng.Intn(m), rng.Intn(m)
		x, y := reviews[a][ia], reviews[b][ib]
		if x == y || has[a][y] || has[b][x] || ownProposal[a] == y || ownProposal[b] == x {
			continue
		}
		reviews[a][ia], reviews[b][ib] = y, x
		delete(has[a], x)
		delete(has[b], y)
		has[a][y] = true
		has[b][x] = true
	}

	for e := range reviews {
		rng.Shuffle(len(reviews[e]), func(i, j int) { reviews[e][i], reviews[e][j] = reviews[e][j], reviews[e][i] })
	}
	return reviews
}

// ErrNoCompletedRankings means no evaluator completed their ranking: there are no results to
// calculate (DEC-12, RES-E6).
var ErrNoCompletedRankings = errors.New("no evaluator completed their ranking")

// tally is what a set of votes gives one proposal: its MBC points (the sum, over its votes, of
// (m′ − position) / (m′ − 1), with m′ the number of proposals the voter ranked), how many votes
// and the sum of the positions it received.
//
// The points are an exact fraction: evaluators who declared a conflict of interest without a
// replacement rank fewer proposals than m (DEC-51), so votes of different sub-list sizes add up
// with different denominators, and equal scores must still tie exactly (DEC-43).
type tally struct {
	points           *big.Rat
	votes, positions int
}

// voteValue is what one vote gives its proposal: (m′ − position) / (m′ − 1), from 0 to 1, with m′
// the size of the voter's sub-list (RES-02).
func voteValue(v *Vote, size int) *big.Rat {
	return big.NewRat(int64(size-v.RankPosition), int64(size-1))
}

func (t tally) total() *big.Rat {
	if t.points == nil {
		return new(big.Rat)
	}
	return t.points
}

func (t tally) add(v *Vote, size int) tally {
	return tally{points: new(big.Rat).Add(t.total(), voteValue(v, size)), votes: t.votes + 1, positions: t.positions + v.RankPosition}
}

func (t tally) remove(v *Vote, size int) tally {
	return tally{points: new(big.Rat).Sub(t.total(), voteValue(v, size)), votes: t.votes - 1, positions: t.positions - v.RankPosition}
}

// score is the MBC: the points over the votes, from 0 to 1 (RES-02).
func (t tally) score() float64 {
	if t.votes == 0 {
		return 0
	}
	f, _ := new(big.Rat).Quo(t.total(), big.NewRat(int64(t.votes), 1)).Float64()
	return f
}

// cmp compares the MBC of two proposals with votes exactly, as fractions: 1 if t scores higher,
// -1 if lower, 0 on a tie. Comparing fractions makes equal scores tie even when they are not
// round numbers (2/6 and 1/3), which comparing floats would not guarantee.
func (t tally) cmp(o tally) int {
	a := new(big.Rat).Mul(t.total(), big.NewRat(int64(o.votes), 1))
	b := new(big.Rat).Mul(o.total(), big.NewRat(int64(t.votes), 1))
	return a.Cmp(b)
}

// tallyVotes adds up the ballots of every evaluator not in skip. sizes holds the number of
// proposals each evaluator ranked, at least two.
func tallyVotes(ballots map[uuid.UUID][]*Vote, sizes map[uuid.UUID]int, skip map[uuid.UUID]bool) map[uuid.UUID]tally {
	out := make(map[uuid.UUID]tally)
	for voter, ballot := range ballots {
		if skip[voter] {
			continue
		}
		for _, v := range ballot {
			out[v.AttachmentID] = out[v.AttachmentID].add(v, sizes[voter])
		}
	}
	return out
}

// CalculateModifiedBordaCount calculates the results of an event (RES-02 to RES-04). It returns
// ErrNoCompletedRankings when no evaluator completed their ranking.
//
// The steps follow Merrifield & Saari (2009):
//  1. The consensus: the MBC of every proposal over the votes of everyone who completed their
//     ranking (the partial votes of a non-evaluator are discarded).
//  2. Each evaluator's quality Q, measured against the consensus without her own votes
//     (leave-one-out), so her own ranking does not pull the reference toward her (RES-03).
//  3. G: the consensus again, without the votes of the evaluators whose Q is at or below the
//     bad threshold; a proposal whose votes all come from them keeps them, so discarding never
//     leaves a proposal without a place (RES-02). Q is not measured again.
//  4. G′, the official ranking: G with each proposal moved by its author's Q or sanction
//     (RES-04).
//
// Proposals with the same MBC share their place in G, and in G′ when they also move the same.
func (vs *VotingService) CalculateModifiedBordaCount(eventID uuid.UUID, config *VotingConfiguration) (*VotingResults, error) {
	if config == nil {
		return nil, errors.New("voting configuration is required")
	}

	if config.AttachmentsPerEvaluator < 2 {
		return nil, fmt.Errorf("invalid configuration: attachments_per_evaluator must be at least 2, got %d", config.AttachmentsPerEvaluator)
	}

	assignments, err := vs.voteRepo.GetAssignmentsByEventID(eventID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get assignments: %w", err)
	}

	// Without a single completed ranking there is no consensus to order the proposals by, nor to
	// measure anyone against (DEC-12): partial votes are discarded anyway (DEC-06).
	completed := false
	for _, a := range assignments {
		if a.IsCompleted {
			completed = true
			break
		}
	}
	if !completed {
		return nil, ErrNoCompletedRankings
	}

	votes, err := vs.voteRepo.GetByEventID(eventID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get votes: %w", err)
	}

	if len(votes) == 0 {
		return nil, errors.New("no votes found for this event")
	}

	attachments, err := vs.attachmentRepo.GetByEventID(eventID.String())
	if err != nil {
		return nil, fmt.Errorf("failed to get attachments: %w", err)
	}

	if len(attachments) == 0 {
		return nil, errors.New("no attachments found for this event")
	}

	m := config.AttachmentsPerEvaluator

	// Whoever did not complete their ranking is a non-evaluator: their partial votes are
	// discarded, so they neither help nor hurt anyone, and their own proposal is sanctioned
	// below (Merrifield & Saari 2009).
	nonEvaluators := make(map[uuid.UUID]bool)
	for _, a := range assignments {
		if !a.IsCompleted {
			nonEvaluators[a.ParticipantID] = true
		}
	}

	// Each evaluator's sub-list size m′: m, or fewer after a conflict of interest declared without
	// a replacement (DEC-51). Her votes are worth (m′ − position) / (m′ − 1) (RES-02).
	// An assignment never has fewer than two (DEC-51); one stored with fewer is scored with m, as
	// before conflicts existed, since (m′ − position) / (m′ − 1) has no value for m′ = 1.
	sizes := make(map[uuid.UUID]int, len(assignments))
	for _, a := range assignments {
		sizes[a.ParticipantID] = len(a.AttachmentIDs)
		if sizes[a.ParticipantID] < 2 {
			sizes[a.ParticipantID] = m
		}
	}

	ballots := make(map[uuid.UUID][]*Vote)
	for _, vote := range votes {
		if nonEvaluators[vote.VoterID] {
			continue
		}
		ballots[vote.VoterID] = append(ballots[vote.VoterID], vote)
	}

	// 1 and 2: the consensus, and each evaluator's Q against it without her own votes.
	consensus := tallyVotes(ballots, sizes, nil)
	participantQualities := make(map[string]float64)
	for _, a := range assignments {
		if !a.IsCompleted {
			continue
		}
		if q, ok := evaluatorQuality(a, ballots[a.ParticipantID], consensus); ok {
			participantQualities[a.ParticipantID.String()] = q
		}
	}

	// 3: G without the bad evaluators' votes.
	discarded := make(map[uuid.UUID]bool)
	for _, a := range assignments {
		if q, ok := participantQualities[a.ParticipantID.String()]; ok && q <= config.QualityBadThreshold {
			discarded[a.ParticipantID] = true
		}
	}
	final := tallyVotes(ballots, sizes, discarded)
	for id, t := range consensus {
		if final[id].votes == 0 {
			final[id] = t
		}
	}

	var ranked, unevaluated []AttachmentResult
	for _, attachment := range attachments {
		t := final[attachment.GetID()]
		result := AttachmentResult{
			AttachmentID:  attachment.GetID(),
			Filename:      attachment.GetOriginalName(),
			ParticipantID: attachment.GetParticipantID(),
			MBCScore:      t.score(),
			VoteCount:     t.votes,
			NonEvaluator:  nonEvaluators[attachment.GetParticipantID()],
		}
		// An attachment nobody voted on has no score to rank by: a 0 would place it last as if
		// every evaluator had ranked it worst. It is left out of G and G' (rank 0, Unevaluated)
		// and listed after the ranked ones.
		if t.votes == 0 {
			result.Unevaluated = true
			unevaluated = append(unevaluated, result)
			continue
		}
		result.AverageRank = float64(t.positions) / float64(t.votes)
		ranked = append(ranked, result)
	}
	sort.Slice(unevaluated, func(i, j int) bool {
		return unevaluated[i].AttachmentID.String() < unevaluated[j].AttachmentID.String()
	})

	// G by MBC, highest first. Equal scores share the place (1, 2, 2, 4): no order among them is
	// better founded than another, and neither the identifier nor how many votes each received
	// says anything about its merit. They are listed by identifier only so the same votes always
	// give the same list.
	sort.Slice(ranked, func(i, j int) bool {
		if c := final[ranked[i].AttachmentID].cmp(final[ranked[j].AttachmentID]); c != 0 {
			return c > 0
		}
		return ranked[i].AttachmentID.String() < ranked[j].AttachmentID.String()
	})
	for i := range ranked {
		ranked[i].GlobalRank = i + 1
		if i > 0 && final[ranked[i].AttachmentID].cmp(final[ranked[i-1].AttachmentID]) == 0 {
			ranked[i].GlobalRank = ranked[i-1].GlobalRank
		}
	}

	totalVotes := 0
	for _, result := range ranked {
		totalVotes += result.VoteCount
	}

	// G keeps every evaluated proposal, excluded ones included: the votes they received are
	// valid and count in the consensus.
	globalRanking := append(append([]AttachmentResult{}, ranked...), unevaluated...)

	// Under exclusion, the non-evaluators' proposals leave G' and are listed last.
	exclude := config.NonEvaluatorSanction != SanctionPenalty
	var candidates, excluded []AttachmentResult
	for _, result := range ranked {
		if exclude && result.NonEvaluator {
			result.Excluded = true
			result.AdjustedRank = 0
			result.AdjustmentReason = AdjustmentNonEvaluator
			excluded = append(excluded, result)
			continue
		}
		candidates = append(candidates, result)
	}
	var unevaluatedKept []AttachmentResult
	for _, result := range unevaluated {
		if exclude && result.NonEvaluator {
			result.Excluded = true
			result.AdjustmentReason = AdjustmentNonEvaluator
			excluded = append(excluded, result)
			continue
		}
		unevaluatedKept = append(unevaluatedKept, result)
	}

	// 4: the incentive builds G' from G.
	adjustedResults := vs.applyIncentiveSystem(candidates, participantQualities, nonEvaluators, config)

	adjustedRanking := append(adjustedResults, unevaluatedKept...)
	adjustedRanking = append(adjustedRanking, excluded...)

	return &VotingResults{
		ID:                      uuid.New(),
		EventID:                 eventID,
		GlobalRanking:           globalRanking,
		ParticipantQualities:    participantQualities,
		AdjustedRanking:         adjustedRanking,
		TotalParticipants:       len(assignments),
		TotalVotes:              totalVotes,
		AttachmentsPerEvaluator: m,
		CalculatedAt:            time.Now(),
	}, nil
}

// evaluatorQuality implements Q_i = 1 − Σ|R_i(f_j) − RelativeRank(f_j)| / ⌊m²/2⌋ (Merrifield &
// Saari 2009, RES-03) for the evaluator of assignment a, whose valid votes are ballot.
//
// The relative rank of each of her proposals is its order by the consensus without her own votes
// (leave-one-out): with few votes per proposal, her own vote would pull the reference toward her
// ranking and inflate her Q. Proposals with the same score there are put in the order she gave
// them, so a tie costs her nothing. A proposal nobody else voted on has no place without her
// votes and does not count; the rest are measured among themselves, positions included, with
// ⌊m'²/2⌋ for the m' that count. With fewer than two there is nothing to measure: ok is false
// and she has no Q, so she counts as neutral. ⌊m²/2⌋ is the largest possible deviation, reached
// by ranking in exactly the reverse order, so Q spans [0, 1].
func evaluatorQuality(a *Assignment, ballot []*Vote, consensus map[uuid.UUID]tally) (quality float64, ok bool) {
	size := len(a.AttachmentIDs)
	if size < 2 {
		return 0, false
	}
	assigned := make(map[uuid.UUID]bool, len(a.AttachmentIDs))
	for _, id := range a.GetAttachmentUUIDs() {
		assigned[id] = true
	}

	// Her votes per proposal, and the consensus without them.
	own := make(map[uuid.UUID]*Vote)
	others := make(map[uuid.UUID]tally)
	for _, v := range ballot {
		if !assigned[v.AttachmentID] {
			continue
		}
		t, seen := others[v.AttachmentID]
		if !seen {
			t = consensus[v.AttachmentID]
		}
		others[v.AttachmentID] = t.remove(v, size)
		if prev, dup := own[v.AttachmentID]; !dup || v.RankPosition < prev.RankPosition {
			own[v.AttachmentID] = v
		}
	}

	type item struct {
		id     uuid.UUID
		given  int // the position she gave it among the items that count
		others tally
	}
	var items []item
	for id, v := range own {
		if others[id].votes > 0 {
			items = append(items, item{id: id, given: v.RankPosition, others: others[id]})
		}
	}
	if len(items) < 2 {
		return 0, false
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].given != items[j].given {
			return items[i].given < items[j].given
		}
		return items[i].id.String() < items[j].id.String()
	})
	for i := range items {
		items[i].given = i + 1
	}

	reference := append([]item{}, items...)
	sort.SliceStable(reference, func(i, j int) bool {
		if c := reference[i].others.cmp(reference[j].others); c != 0 {
			return c > 0
		}
		return reference[i].given < reference[j].given
	})

	deviation := 0
	for r, it := range reference {
		d := it.given - (r + 1)
		if d < 0 {
			d = -d
		}
		deviation += d
	}

	quality = 1.0 - float64(deviation)/float64(maxRankDeviation(len(items)))
	return math.Max(0, math.Min(1, quality)), true
}

// maxRankDeviation returns ⌊m²/2⌋, the largest Σ|R_i - RelativeRank| over m items:
// the deviation of a ranking that is the exact reverse of the consensus.
func maxRankDeviation(m int) int {
	return m * m / 2
}

// applyIncentiveSystem builds the adjusted ranking G' from G, the official ranking (DEC-02).
// results are the proposals that may have a place in G', in the order of G.
//
// Merrifield & Saari (2009) move the proposal of a good evaluator up n places, and that of a bad
// one down n, "relative to the middle-ranking referees": the proposals of neutral evaluators are
// the frame that stays put. Each proposal gets a key, its position in G minus its shift, and G'
// is the order of those keys. On equal keys a proposal moving up goes before the neutral one it
// lands on, and one moving down goes after it, so the shift is exactly n places past neutral
// proposals; only the ends of the table can cut it short. Positions are counted over results,
// which no longer contains the excluded proposals, so an exclusion leaves no gap to skip.
// Proposals that share their place in G share it among results too, and keep sharing it in G'
// when they move the same.
//
// Under SanctionPenalty the proposal of a non-evaluator moves NonEvaluatorPenalty places down
// instead of the quality adjustment.
func (vs *VotingService) applyIncentiveSystem(results []AttachmentResult, qualities map[string]float64, nonEvaluators map[uuid.UUID]bool, config *VotingConfiguration) []AttachmentResult {
	type keyed struct {
		result    AttachmentResult
		key       int
		direction int // 0 up, 1 neutral, 2 down: order among equal keys
		position  int
	}

	items := make([]keyed, len(results))
	for i, result := range results {
		shift, reason := 0, ""
		quality, hasQuality := qualities[result.ParticipantID.String()]
		switch {
		case nonEvaluators[result.ParticipantID]:
			shift, reason = -config.NonEvaluatorPenalty, AdjustmentNonEvaluator
		case hasQuality && quality >= config.QualityGoodThreshold:
			shift, reason = config.AdjustmentMagnitude, AdjustmentGoodEvaluator
		case hasQuality && quality <= config.QualityBadThreshold:
			shift, reason = -config.AdjustmentMagnitude, AdjustmentBadEvaluator
		}
		result.Adjustment = shift
		result.AdjustmentReason = reason

		direction := 1
		if shift > 0 {
			direction = 0
		} else if shift < 0 {
			direction = 2
		}
		position := i + 1
		if i > 0 && results[i].GlobalRank == results[i-1].GlobalRank {
			position = items[i-1].position
		}
		items[i] = keyed{result: result, key: position - shift, direction: direction, position: position}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].key != items[j].key {
			return items[i].key < items[j].key
		}
		if items[i].direction != items[j].direction {
			return items[i].direction < items[j].direction
		}
		return items[i].position < items[j].position
	})

	adjusted := make([]AttachmentResult, len(items))
	for i, item := range items {
		item.result.AdjustedRank = i + 1
		if i > 0 {
			prev := items[i-1]
			if item.key == prev.key && item.direction == prev.direction && item.position == prev.position {
				item.result.AdjustedRank = adjusted[i-1].AdjustedRank
			}
		}
		adjusted[i] = item.result
	}
	return adjusted
}

// ValidateVotingConfiguration ensures the mathematical parameters are valid
func (vs *VotingService) ValidateVotingConfiguration(config *VotingConfiguration, totalAttachments, totalParticipants int) error {
	m := config.AttachmentsPerEvaluator
	k := totalAttachments
	n := totalParticipants

	if m <= 0 {
		return errors.New("attachments per evaluator must be positive")
	}

	minM, maxPossibleM, _ := VotingBounds(k)

	if m > maxPossibleM {
		return fmt.Errorf("attachments per evaluator cannot exceed %d (conflict of interest prevents evaluating own files)", maxPossibleM)
	}

	if config.QualityGoodThreshold <= config.QualityBadThreshold {
		return errors.New("good quality threshold must be higher than bad quality threshold")
	}
	if config.QualityGoodThreshold > 1.0 || config.QualityBadThreshold < 0.0 {
		return errors.New("quality thresholds must be in [0, 1] range")
	}

	if m < minM {
		return fmt.Errorf("minimum m is %d with %d attachments (max possible: %d)", minM, k, maxPossibleM)
	}

	if err := checkAdjustmentMagnitude(config.AdjustmentMagnitude, k); err != nil {
		return err
	}

	totalEvaluations := n * m
	minRequiredEvaluations := k * config.MinEvaluationsPerFile
	if totalEvaluations < minRequiredEvaluations {
		return fmt.Errorf("insufficient total evaluations: need %d, have %d", minRequiredEvaluations, totalEvaluations)
	}

	return nil
}
