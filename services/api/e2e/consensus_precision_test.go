//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
)

// The consensus over HTTP (#656): each evaluator's quality is measured without her own votes, G
// is computed again without the bad evaluators, and proposals with the same score share their
// place in G and, when they move the same, in G′.
//
// The event is the main case of the paper's reference tests (paper_reference_test.go): four
// participants a, b, c and d, one proposal each (A, B, C, D) and m = 3, so everyone ranks the
// other three, whatever the random assignment:
//
//	a ranks B, C, D   b ranks A, C, D   c ranks A, B, D   d ranks C, A, B
//
// Without her own votes, Q is 0.5 for a, 1 for b and c, and 0 for d (against G with her own vote
// she had 0.5). n = 1 for four proposals.
func TestConsensusPrecision(t *testing.T) {
	t.Run("[RES-02][RES-03][RES-04] with the default thresholds, d's votes leave G and the recalculation shows each Q measured without one's own votes", testConsensusDefaultThresholds)
	t.Run("[RES-02][RES-04][RES-05][VOT-02][VOT-11] with the strict level (0.8 and 0.55), B and C share their place in G and in G′, also for the public", testConsensusSharedPlaces)
}

type consensusEvent struct {
	eventID   string
	organizer user
	people    [4]user   // a, b, c, d
	proposals [4]string // A, B, C, D
}

// openConsensusEvent opens the voting of the four-person event with the given configuration and
// sends the four rankings of the main case.
func openConsensusEvent(t *testing.T, config map[string]any) consensusEvent {
	t.Helper()
	e := consensusEvent{organizer: signUp(t, "OrganizadoraConsenso")}
	e.eventID = createEvent(t, e.organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	for i := range e.people {
		e.people[i] = participantSignUp(t, fmt.Sprintf("Consenso%c", 'A'+i))
		registerIn(t, e.eventID, e.people[i])
		e.proposals[i] = upload(t, e.eventID, e.people[i], fmt.Sprintf("propuesta-%c.txt", 'a'+i), fmt.Sprintf("Propuesta %c", 'A'+i))
	}
	config["attachments_per_evaluator"] = 3
	r = do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14), "voting_config": config,
	})
	expect(t, r, http.StatusOK, "open voting")

	const a, b, c, d = 0, 1, 2, 3
	e.rank(t, a, b, c, d)
	e.rank(t, b, a, c, d)
	e.rank(t, c, a, b, d)
	e.rank(t, d, c, a, b)
	r = do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish the results")
	return e
}

// rank sends the ranking of person i: the proposals of the given people, best first.
func (e consensusEvent) rank(t *testing.T, i int, best ...int) {
	t.Helper()
	p := e.people[i]
	r := do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/participants/"+p.ID+"/assignment", p.Token, nil)
	expect(t, r, http.StatusOK, "assignment of "+p.Email)
	rankings := make([]map[string]any, 0, len(best))
	for pos, owner := range best {
		rankings = append(rankings, map[string]any{"attachment_id": e.proposals[owner], "rank": pos + 1})
	}
	r = do(t, http.MethodPost, "/api/v1/events/"+e.eventID+"/participants/"+p.ID+"/ranking-votes", p.Token, map[string]any{
		"assignment_id": str(r.Body, "assignment", "id"), "rankings": rankings,
	})
	expect(t, r, http.StatusCreated, "ranking of "+p.Email)
}

// places returns, for each of A, B, C, D, the field (global_rank or adjusted_rank) of its row in
// the ranking.
func (e consensusEvent) places(t *testing.T, ranking any, key string) [4]float64 {
	t.Helper()
	rows, _ := ranking.([]any)
	var out [4]float64
	for i, id := range e.proposals {
		found := false
		for _, row := range rows {
			if str(row, "attachment_id") == id {
				out[i], _ = field(row, key).(float64)
				found = true
			}
		}
		if !found {
			t.Fatalf("proposal %c missing from %v", 'A'+i, rows)
		}
	}
	return out
}

func testConsensusDefaultThresholds(t *testing.T) {
	e := openConsensusEvent(t, map[string]any{})

	// G without d's votes: A = 4/4, B = 3/4, C = 2/4, D = 0; 9 votes. G′ (b and c good, d bad):
	// B, A, C, D.
	r := do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/distributed-results", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "results as the author")
	data := field(r.Body, "data")
	if got := e.places(t, field(data, "global_ranking"), "global_rank"); got != [4]float64{1, 2, 3, 4} {
		t.Fatalf("G places %v, want [1 2 3 4]: %s", got, r.Raw)
	}
	if got := e.places(t, field(data, "adjusted_ranking"), "adjusted_rank"); got != [4]float64{2, 1, 3, 4} {
		t.Fatalf("G′ places %v, want [2 1 3 4]: %s", got, r.Raw)
	}
	if got := field(data, "total_votes"); got != float64(9) {
		t.Fatalf("total votes %v, want 9 (d's three are discarded): %s", got, r.Raw)
	}

	r = do(t, http.MethodPost, "/api/v1/events/"+e.eventID+"/distributed-results/recalculate", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "recalculate as the author")
	qualities := field(r.Body, "data", "participant_qualities")
	for i, want := range []float64{0.5, 1, 1, 0} {
		if got := field(qualities, e.people[i].ID); got != want {
			t.Fatalf("Q of %c = %v, want %v: %s", 'a'+i, got, want, r.Raw)
		}
	}
}

func testConsensusSharedPlaces(t *testing.T) {
	e := openConsensusEvent(t, map[string]any{"quality_level": "strict"})

	// [VOT-02][VOT-11] The configuration keeps the strict level with its default thresholds.
	r := do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/voting-config", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "applied configuration")
	for key, want := range map[string]any{"quality_level": "strict", "quality_good_threshold": 0.8, "quality_bad_threshold": 0.55} {
		if got := field(r.Body, "data", key); got != want {
			t.Fatalf("applied configuration %s = %v, want %v: %s", key, got, want, r.Raw)
		}
	}

	// a (Q = 0.5) and d (Q = 0) are bad: G from b and c only, A = 1, B = C = 0.5, D = 0 → places 1, 2, 2, 4.
	// G′: B and C move up from the same place and share the 1st, A drops to 3rd, D stays 4th.
	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/distributed-results", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "results as the author")
	data := field(r.Body, "data")
	if got := e.places(t, field(data, "global_ranking"), "global_rank"); got != [4]float64{1, 2, 2, 4} {
		t.Fatalf("G places %v, want [1 2 2 4]: %s", got, r.Raw)
	}
	if got := e.places(t, field(data, "adjusted_ranking"), "adjusted_rank"); got != [4]float64{3, 1, 1, 4} {
		t.Fatalf("G′ places %v, want [3 1 1 4]: %s", got, r.Raw)
	}

	// The public receives the same shared places in G′, and still no Q.
	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/distributed-results", "", nil)
	expect(t, r, http.StatusOK, "results without a session")
	if got := e.places(t, field(r.Body, "data", "adjusted_ranking"), "adjusted_rank"); got != [4]float64{3, 1, 1, 4} {
		t.Fatalf("public G′ places %v, want [3 1 1 4]: %s", got, r.Raw)
	}
	if field(r.Body, "data", "participant_qualities") != nil {
		t.Fatalf("the public receives the qualities: %s", r.Raw)
	}
}
