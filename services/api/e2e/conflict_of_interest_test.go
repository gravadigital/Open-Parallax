//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Conflicts of interest over HTTP (#657): an evaluator declares a conflict with a proposal of
// their assignment before sending their ranking, and it is replaced at once, or dropped when no
// proposal is available; the event's author and the admins see the conflicts per proposal, never
// who declared them.
func TestConflictOfInterest(t *testing.T) {
	t.Run("[VOT-15][VOT-16][VOT-06][VOT-E23][VOT-E24][VOT-E25][VOT-17][VOT-E22][INS-E18] a declared conflict is replaced, limited, refused after the ranking or out of voting, and shown to the author without who declared it", testConflictReplaced)
	t.Run("[VOT-15][VOT-08][RES-02] without a replacement the evaluator ranks one proposal fewer and the results are published", testConflictWithoutReplacement)
	t.Run("[VOT-E26] a declaration that would leave a single proposal is refused", testConflictNotAllowed)
}

type conflictEvent struct {
	eventID   string
	organizer user
	people    []user
	proposals []string // proposals[i] is people[i]'s
}

func openConflictEvent(t *testing.T, k, m int) conflictEvent {
	t.Helper()
	e := conflictEvent{organizer: signUp(t, "OrganizadoraConflictos")}
	e.eventID = createEvent(t, e.organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	for i := range k {
		p := participantSignUp(t, fmt.Sprintf("Conflicto%c", 'A'+i))
		registerIn(t, e.eventID, p)
		e.people = append(e.people, p)
		e.proposals = append(e.proposals, upload(t, e.eventID, p, fmt.Sprintf("propuesta-%c.txt", 'a'+i), fmt.Sprintf("Propuesta %c", 'A'+i)))
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14), "voting_config": map[string]any{"attachments_per_evaluator": m},
	})
	expect(t, r, http.StatusOK, "open voting")
	return e
}

func (e conflictEvent) assignment(t *testing.T, i int) response {
	t.Helper()
	p := e.people[i]
	r := do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/participants/"+p.ID+"/assignment", p.Token, nil)
	expect(t, r, http.StatusOK, "assignment of "+p.Email)
	return r
}

func assignedIDs(r response) []string {
	items, _ := field(r.Body, "assignment", "attachments").([]any)
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = str(it, "id")
	}
	return ids
}

func (e conflictEvent) declare(t *testing.T, i int, attachment, reason string, token string) response {
	t.Helper()
	return do(t, http.MethodPost, "/api/v1/events/"+e.eventID+"/participants/"+e.people[i].ID+"/conflicts", token,
		map[string]any{"attachment_id": attachment, "reason": reason})
}

// rankAll sends person i's ranking of her current assignment, in its order.
func (e conflictEvent) rankAll(t *testing.T, i int) response {
	t.Helper()
	r := e.assignment(t, i)
	ids := assignedIDs(r)
	rankings := make([]map[string]any, len(ids))
	for pos, id := range ids {
		rankings[pos] = map[string]any{"attachment_id": id, "rank": pos + 1}
	}
	return do(t, http.MethodPost, "/api/v1/events/"+e.eventID+"/participants/"+e.people[i].ID+"/ranking-votes", e.people[i].Token,
		map[string]any{"assignment_id": str(r.Body, "assignment", "id"), "rankings": rankings})
}

func contains(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func testConflictReplaced(t *testing.T) {
	e := openConflictEvent(t, 6, 3) // limit max(1, ⌊3/4⌋) = 1; two proposals are always free

	before := assignedIDs(e.assignment(t, 0))
	conflicted := before[1]
	r := e.declare(t, 0, conflicted, "personal", e.people[0].Token)
	expect(t, r, http.StatusCreated, "declare a conflict")
	if field(r.Body, "replaced") != true || field(r.Body, "conflicts_declared") != float64(1) || field(r.Body, "conflict_limit") != float64(1) {
		t.Fatalf("declaration answer: %s", r.Raw)
	}
	after := assignedIDs(e.assignment(t, 0))
	replacement := after[1]
	if len(after) != 3 || after[0] != before[0] || after[2] != before[2] {
		t.Fatalf("the other proposals keep their number: before %v, after %v", before, after)
	}
	if replacement == conflicted || contains(before, replacement) || replacement == e.proposals[0] {
		t.Fatalf("replacement %s is the conflicted, an assigned or the own proposal: before %v", replacement, before)
	}
	got := e.assignment(t, 0)
	if field(got.Body, "assignment", "conflicts_declared") != float64(1) || field(got.Body, "assignment", "conflict_limit") != float64(1) {
		t.Fatalf("VOT-06: the assignment says the conflicts declared and the limit: %s", got.Raw)
	}

	r = e.declare(t, 0, after[0], "institutional", e.people[0].Token)
	expect(t, r, http.StatusConflict, "a second conflict over the limit")
	if str(r.Body, "code") != "CONFLICT_LIMIT_REACHED" || field(r.Body, "limit") != float64(1) {
		t.Fatalf("over the limit: %s", r.Raw)
	}

	r = e.declare(t, 1, e.proposals[1], "personal", e.people[1].Token)
	expect(t, r, http.StatusBadRequest, "a conflict with a proposal outside the assignment")
	if str(r.Body, "code") != "ATTACHMENT_NOT_ASSIGNED" {
		t.Fatalf("outside the assignment: %s", r.Raw)
	}

	admin := logIn(t, adminEmail, seededPassword)
	someone := assignedIDs(e.assignment(t, 1))[0]
	for who, u := range map[string]user{"author": e.organizer, "admin": admin} {
		r = e.declare(t, 1, someone, "personal", u.Token)
		expect(t, r, http.StatusForbidden, who+" declares for a participant")
	}

	expect(t, e.rankAll(t, 0), http.StatusCreated, "ranking of the new assignment")
	expect(t, e.rankAll(t, 2), http.StatusCreated, "ranking of person 2")
	r = e.declare(t, 2, assignedIDs(e.assignment(t, 2))[0], "personal", e.people[2].Token)
	expect(t, r, http.StatusConflict, "a conflict after the ranking")
	if str(r.Body, "code") != "RANKING_ALREADY_SUBMITTED" {
		t.Fatalf("after the ranking: %s", r.Raw)
	}

	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/voting-statistics", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "voting progress as the author")
	data := field(r.Body, "data")
	rows, _ := field(data, "conflicts_by_proposal").([]any)
	if field(data, "conflicts_declared") != float64(1) || len(rows) != 1 {
		t.Fatalf("VOT-17: one conflict, on one proposal: %s", r.Raw)
	}
	row, _ := rows[0].(map[string]any)
	if row["attachment_id"] != conflicted || row["count"] != float64(1) || row["personal"] != float64(1) || row["institutional"] != float64(0) || len(row) != 4 {
		t.Fatalf("VOT-17: per proposal and reason, nothing else: %v", row)
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/voting-statistics", e.people[3].Token, nil)
	expect(t, r, http.StatusForbidden, "voting progress as a participant")

	r = do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish the results")
	r = e.declare(t, 3, assignedIDs(e.assignment(t, 3))[0], "personal", e.people[3].Token)
	expect(t, r, http.StatusBadRequest, "a conflict in results")
	if str(r.Body, "code") != "INVALID_EVENT_STAGE" || str(r.Body, "current_stage") != "results" {
		t.Fatalf("VOT-E22: %s", r.Raw)
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/distributed-results", "", nil)
	expect(t, r, http.StatusOK, "public results")
	if strings.Contains(string(r.Raw), "conflict") {
		t.Fatalf("VOT-17: the conflicts never appear in the results: %s", r.Raw)
	}
}

func testConflictWithoutReplacement(t *testing.T) {
	e := openConflictEvent(t, 4, 3) // m = k − 1: no replacement is ever available

	before := assignedIDs(e.assignment(t, 0))
	r := e.declare(t, 0, before[0], "institutional", e.people[0].Token)
	expect(t, r, http.StatusCreated, "declare a conflict without replacement")
	if field(r.Body, "replaced") != false {
		t.Fatalf("no replacement expected: %s", r.Raw)
	}
	after := assignedIDs(e.assignment(t, 0))
	if len(after) != 2 || after[0] != before[1] || after[1] != before[2] {
		t.Fatalf("the evaluator keeps the other two, moved up a number: before %v, after %v", before, after)
	}

	// A ranking of three positions no longer fits the assignment of two.
	a := e.assignment(t, 0)
	r = do(t, http.MethodPost, "/api/v1/events/"+e.eventID+"/participants/"+e.people[0].ID+"/ranking-votes", e.people[0].Token, map[string]any{
		"assignment_id": str(a.Body, "assignment", "id"),
		"rankings": []map[string]any{
			{"attachment_id": before[0], "rank": 1}, {"attachment_id": after[0], "rank": 2}, {"attachment_id": after[1], "rank": 3},
		},
	})
	expect(t, r, http.StatusBadRequest, "a ranking with the conflicted proposal")

	for i := range e.people {
		expect(t, e.rankAll(t, i), http.StatusCreated, fmt.Sprintf("ranking of person %d", i))
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+e.eventID+"/stage", e.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish the results")
	r = do(t, http.MethodGet, "/api/v1/events/"+e.eventID+"/distributed-results", e.organizer.Token, nil)
	expect(t, r, http.StatusOK, "results as the author")
	rows, _ := field(r.Body, "data", "global_ranking").([]any)
	if len(rows) != 4 {
		t.Fatalf("every proposal is in G: %s", r.Raw)
	}
	for _, row := range rows {
		if score, _ := field(row, "mbc_score").(float64); score < 0 || score > 1 {
			t.Fatalf("RES-02: an MBC out of [0, 1] with a sub-list of two: %s", r.Raw)
		}
	}
}

func testConflictNotAllowed(t *testing.T) {
	e := openConflictEvent(t, 3, 2) // k = 3, m = 2: nothing to replace with, and one would be left
	r := e.declare(t, 0, assignedIDs(e.assignment(t, 0))[0], "personal", e.people[0].Token)
	expect(t, r, http.StatusConflict, "a conflict that leaves a single proposal")
	if str(r.Body, "code") != "CONFLICT_NOT_ALLOWED" {
		t.Fatalf("VOT-E26: %s", r.Raw)
	}
	if got := assignedIDs(e.assignment(t, 0)); len(got) != 2 {
		t.Fatalf("the assignment did not change: %v", got)
	}
}
