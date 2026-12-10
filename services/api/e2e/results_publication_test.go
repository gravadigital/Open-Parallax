//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"
)

// Publishing the results over HTTP: without a completed ranking the organizer is refused and the
// event stays in voting without telling anyone; once a participant sends their ranking the
// organizer publishes, and two simultaneous publications publish once.
func TestResultsPublication(t *testing.T) {
	t.Run("[RES-E6][RES-01][DEC-12][GAR-17][NOT-01] without a completed ranking the organizer cannot publish and nobody is told, in the web or by email", testPublishWithoutRankings)
	t.Run("[GAR-17][EVE-E11][NOT-01] two simultaneous publications publish once and notify once, in the web and by email", testSimultaneousPublications)
	t.Run("[GAR-23][VOT-E10][RES-01] rankings sent while the organizer publishes are either counted in the results or refused as out of voting, never stored late", testRankingsWhilePublishing)
}

type votingE2E struct {
	eventID      string
	organizer    user
	participants []user
}

// openVoting creates an event with three participants, each with a proposal, and opens its voting.
func openVoting(t *testing.T) votingE2E {
	t.Helper()
	v := votingE2E{organizer: signUp(t, "Organizadora")}
	v.eventID = createEvent(t, v.organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	for i := 0; i < 3; i++ {
		p := participantSignUp(t, fmt.Sprintf("Evaluador%d", i+1))
		registerIn(t, v.eventID, p)
		upload(t, v.eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
		v.participants = append(v.participants, p)
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14),
		"voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")
	return v
}

// sendRanking sends the whole ranking of the participant, in the order of the assignment.
func (v votingE2E) sendRanking(t *testing.T, p user) {
	t.Helper()
	r := v.postRanking(t, p, v.wholeRanking(t, p))
	expect(t, r, http.StatusCreated, "ranking of "+p.Email)
}

// wholeRanking reads the participant's assignment and builds their whole ranking, in its order.
func (v votingE2E) wholeRanking(t *testing.T, p user) map[string]any {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/participants/"+p.ID+"/assignment", p.Token, nil)
	expect(t, r, http.StatusOK, "assignment of "+p.Email)
	attachments, _ := field(r.Body, "assignment", "attachments").([]any)
	rankings := make([]map[string]any, 0, len(attachments))
	for i, a := range attachments {
		rankings = append(rankings, map[string]any{"attachment_id": str(a, "id"), "rank": i + 1})
	}
	return map[string]any{"assignment_id": str(r.Body, "assignment", "id"), "rankings": rankings}
}

func (v votingE2E) postRanking(t *testing.T, p user, body map[string]any) response {
	t.Helper()
	return do(t, http.MethodPost, "/api/v1/events/"+v.eventID+"/participants/"+p.ID+"/ranking-votes", p.Token, body)
}

func (v votingE2E) stage(t *testing.T) string {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID, v.organizer.Token, nil)
	expect(t, r, http.StatusOK, "read event")
	return str(r.Body, "data", "stage")
}

// resultsNotifications counts the in-app notices the participant got that this event moved to results.
func (v votingE2E) resultsNotifications(t *testing.T, p user) int {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/notifications", p.Token, nil)
	expect(t, r, http.StatusOK, "notifications of "+p.Email)
	items, _ := field(r.Body, "data").([]any)
	n := 0
	for _, it := range items {
		if str(it, "type") == "stage_changed" && str(it, "event", "id") == v.eventID && str(it, "data", "stage") == "results" {
			n++
		}
	}
	return n
}

func testPublishWithoutRankings(t *testing.T) {
	v := openVoting(t)

	r := do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusConflict, "publish without rankings")
	if got := str(r.Body, "code"); got != "NO_COMPLETED_RANKINGS" {
		t.Fatalf("publish without rankings: code %q, want NO_COMPLETED_RANKINGS: %s", got, r.Raw)
	}
	if got := v.stage(t); got != "voting" {
		t.Fatalf("after the refusal the event is in %q, want voting", got)
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/distributed-results", "", nil)
	expect(t, r, http.StatusForbidden, "public results while in voting")
	for _, p := range v.participants {
		if n := v.resultsNotifications(t, p); n != 0 {
			t.Fatalf("%s got %d results notices after the refusal, want none", p.Email, n)
		}
	}

	// The voting goes on: a participant sends their ranking and the organizer publishes.
	v.sendRanking(t, v.participants[0])
	r = do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish with one completed ranking")
	r = do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/distributed-results", "", nil)
	expect(t, r, http.StatusOK, "public results")
	// The emails go out in the background: once the one of the publication arrived, any sent by the
	// refusal before it would be there too.
	for _, p := range v.participants {
		mailTo(t, p.Email, resultsSubject)
		if n := mailCount(t, p.Email, resultsSubject); n != 1 {
			t.Fatalf("%s got %d «%s» emails, want only the one of the publication: the refusal must not email", p.Email, n, resultsSubject)
		}
	}
}

const resultsSubject = "avanzó a la etapa Resultados"

// emailsSettle is how long the test waits after the first stage email for a second one that
// should not come; the emails of one request leave together in one background send.
const emailsSettle = 3 * time.Second

func testSimultaneousPublications(t *testing.T) {
	v := openVoting(t)
	for _, p := range v.participants {
		v.sendRanking(t, p)
	}

	statuses := make([]int, 2)
	codes := make([]string, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{"stage": "results"})
			statuses[i], codes[i] = r.Status, str(r.Body, "code")
		}(i)
	}
	wg.Wait()

	ok, refused := 0, 0
	for i, s := range statuses {
		switch {
		case s == http.StatusOK:
			ok++
		case s == http.StatusBadRequest && codes[i] == "INVALID_TRANSITION":
			refused++
		default:
			t.Fatalf("publication %d answered %d %q", i, s, codes[i])
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("two simultaneous publications: %d published and %d refused, want 1 and 1", ok, refused)
	}
	if got := v.stage(t); got != "results" {
		t.Fatalf("after publishing the event is in %q, want results", got)
	}
	for _, p := range v.participants {
		if n := v.resultsNotifications(t, p); n != 1 {
			t.Fatalf("%s got %d results notices, want exactly 1", p.Email, n)
		}
	}
	for _, p := range v.participants {
		mailTo(t, p.Email, resultsSubject)
	}
	time.Sleep(emailsSettle)
	for _, p := range v.participants {
		if n := mailCount(t, p.Email, resultsSubject); n != 1 {
			t.Fatalf("%s got %d «%s» emails, want exactly 1", p.Email, n, resultsSubject)
		}
	}
}

// Two participants send their rankings at the same time the organizer publishes. Whatever the
// interleaving, each ranking is either stored before the calculation and counted, or refused as out
// of voting; one stored after the results were calculated would be accepted and missing from them.
func testRankingsWhilePublishing(t *testing.T) {
	v := openVoting(t)
	v.sendRanking(t, v.participants[0])
	late := v.participants[1:]
	bodies := make([]map[string]any, len(late))
	for i, p := range late {
		bodies[i] = v.wholeRanking(t, p)
	}

	statuses := make([]int, len(late))
	stages := make([]string, len(late))
	var published response
	var start, wg sync.WaitGroup
	start.Add(1)
	for i, p := range late {
		wg.Add(1)
		go func(i int, p user) {
			defer wg.Done()
			start.Wait()
			r := v.postRanking(t, p, bodies[i])
			statuses[i], stages[i] = r.Status, str(r.Body, "current_stage")
		}(i, p)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		start.Wait()
		published = do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{"stage": "results"})
	}()
	start.Done()
	wg.Wait()

	expect(t, published, http.StatusOK, "publish while rankings arrive")
	counted := 1
	for i, p := range late {
		switch {
		case statuses[i] == http.StatusCreated:
			counted++
		case statuses[i] == http.StatusBadRequest && stages[i] == "results":
		default:
			t.Fatalf("ranking of %s answered %d (stage %q), want 201 or 400 in results", p.Email, statuses[i], stages[i])
		}
	}
	r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/distributed-results", v.organizer.Token, nil)
	expect(t, r, http.StatusOK, "results for the organizer")
	total, _ := field(r.Body, "data", "total_votes").(float64)
	if got, want := int(total), 2*counted; got != want {
		t.Fatalf("the results count %d votes, want %d: the %d accepted rankings of 2 proposals each", got, want, counted)
	}
	for i, p := range late {
		r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/participants/"+p.ID+"/assignment", p.Token, nil)
		expect(t, r, http.StatusOK, "assignment of "+p.Email+" in results")
		completed, _ := field(r.Body, "assignment", "is_completed").(bool)
		if completed != (statuses[i] == http.StatusCreated) {
			t.Fatalf("%s: ranking answered %d but the assignment is completed=%v", p.Email, statuses[i], completed)
		}
	}

	// Once published, a ranking is refused as out of voting and nothing changes.
	r = v.postRanking(t, v.participants[0], v.wholeRanking(t, v.participants[0]))
	expect(t, r, http.StatusBadRequest, "ranking after publishing")
	if got := str(r.Body, "current_stage"); got != "results" {
		t.Fatalf("ranking after publishing: current_stage %q, want results", got)
	}
}
