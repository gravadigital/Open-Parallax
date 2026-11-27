//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
)

// Nobody acts on a participant's behalf (DEC-11): the event author and an admin are refused,
// with 403 FORBIDDEN, when they upload the proposal, read the assignment, save or read the
// draft, or send the ranking of a participant, and nothing they sent is stored. The participant
// still does all of it.
func TestNobodyActsForAParticipant(t *testing.T) {
	t.Run("[INS-E18] the author and an admin cannot upload, read the assignment, save or read the draft, or send the ranking of a participant", testNobodyActsForAParticipant)
}

func testNobodyActsForAParticipant(t *testing.T) {
	author := signUp(t, "Autora")
	admin := logIn(t, adminEmail, seededPassword)
	others := map[string]user{"author": author, "admin": admin}

	eventID := createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")

	participants := make([]user, 3)
	for i := range participants {
		p := signUp(t, fmt.Sprintf("Inscrita%d", i+1))
		r := do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", "", map[string]any{
			"participant_name": fmt.Sprintf("Inscrita %d", i+1), "participant_email": p.Email,
		})
		expect(t, r, http.StatusCreated, "register "+p.Email)
		participants[i] = p
	}
	target := participants[0]

	forbidden := func(r response, what string) {
		t.Helper()
		expect(t, r, http.StatusForbidden, what)
		if code := str(r.Body, "error"); code != "FORBIDDEN" {
			t.Fatalf("%s: error %q, want FORBIDDEN: %s", what, code, r.Raw)
		}
	}

	// Upload on the participant's behalf, during participation.
	for who, other := range others {
		forbidden(send(t, uploadRequest(t, eventID, target, who+".txt", "Propuesta de "+who), other.Token),
			who+" uploads the proposal of a participant")
	}
	// Nothing was stored: the participant's own upload is their first one (no 409).
	for i, p := range participants {
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
	}

	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14),
		"voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")

	base := "/api/v1/events/" + eventID + "/participants/" + target.ID
	r = do(t, http.MethodGet, base+"/assignment", target.Token, nil)
	expect(t, r, http.StatusOK, "assignment of the participant")
	assignmentID := str(r.Body, "assignment", "id")
	attachments, _ := field(r.Body, "assignment", "attachments").([]any)
	if assignmentID == "" || len(attachments) != 2 {
		t.Fatalf("assignment of the participant: %s", r.Raw)
	}
	rankings := make([]map[string]any, 0, len(attachments))
	for i, a := range attachments {
		rankings = append(rankings, map[string]any{"attachment_id": a.(map[string]any)["id"], "rank": i + 1})
	}
	ranking := map[string]any{"assignment_id": assignmentID, "rankings": rankings}
	draft := map[string]any{"rankings": rankings}

	for who, other := range others {
		forbidden(do(t, http.MethodGet, base+"/assignment", other.Token, nil), who+" reads the assignment of a participant")
		forbidden(do(t, http.MethodPut, base+"/vote-draft", other.Token, draft), who+" saves the draft of a participant")
		forbidden(do(t, http.MethodGet, base+"/vote-draft", other.Token, nil), who+" reads the draft of a participant")
		forbidden(do(t, http.MethodPost, base+"/ranking-votes", other.Token, ranking), who+" sends the ranking of a participant")
	}

	// Nothing was stored on the participant's behalf.
	r = do(t, http.MethodGet, base+"/vote-draft", target.Token, nil)
	expect(t, r, http.StatusNotFound, "draft of the participant after the refused attempts")
	r = do(t, http.MethodGet, base+"/assignment", target.Token, nil)
	expect(t, r, http.StatusOK, "assignment of the participant after the refused attempts")
	if field(r.Body, "assignment", "is_completed") != false {
		t.Fatalf("the assignment was completed by someone else: %s", r.Raw)
	}

	// The participant still saves, reads and sends their own.
	r = do(t, http.MethodPut, base+"/vote-draft", target.Token, draft)
	expect(t, r, http.StatusOK, "the participant saves their draft")
	r = do(t, http.MethodGet, base+"/vote-draft", target.Token, nil)
	expect(t, r, http.StatusOK, "the participant reads their draft")
	r = do(t, http.MethodPost, base+"/ranking-votes", target.Token, ranking)
	expect(t, r, http.StatusCreated, "the participant sends their ranking")
}

// The draft's own validation is all that is left once the participant is the caller: a
// malformed participant id is stopped before it by the permission check (400 BAD_REQUEST), and a
// bad draft answers INVALID_PAYLOAD or INVALID_ATTACHMENT_ID.
func TestDraftValidationForTheParticipant(t *testing.T) {
	t.Run("[INS-E18][VOT-E14] a malformed participant id answers BAD_REQUEST and a bad draft its own code", testDraftValidationForTheParticipant)
}

func testDraftValidationForTheParticipant(t *testing.T) {
	author := signUp(t, "Autora")
	eventID := createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	participants := make([]user, 3)
	for i := range participants {
		p := signUp(t, fmt.Sprintf("Evaluadora%d", i+1))
		r := do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", "", map[string]any{
			"participant_name": fmt.Sprintf("Evaluadora %d", i+1), "participant_email": p.Email,
		})
		expect(t, r, http.StatusCreated, "register "+p.Email)
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
		participants[i] = p
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14),
		"voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")
	me := participants[0]
	events := "/api/v1/events/" + eventID + "/participants/"

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		r = do(t, method, events+"not-a-uuid/vote-draft", me.Token, map[string]any{"rankings": []any{}})
		expect(t, r, http.StatusBadRequest, method+" draft with a malformed participant id")
		if code := str(r.Body, "error"); code != "BAD_REQUEST" {
			t.Fatalf("%s draft with a malformed participant id: error %q, want BAD_REQUEST: %s", method, code, r.Raw)
		}
	}

	r = do(t, http.MethodPut, events+me.ID+"/vote-draft", me.Token, map[string]any{})
	expect(t, r, http.StatusBadRequest, "draft without rankings")
	if code := str(r.Body, "code"); code != "INVALID_PAYLOAD" {
		t.Fatalf("draft without rankings: code %q, want INVALID_PAYLOAD: %s", code, r.Raw)
	}
	r = do(t, http.MethodPut, events+me.ID+"/vote-draft", me.Token, map[string]any{
		"rankings": []map[string]any{{"attachment_id": "not-a-uuid", "rank": 1}},
	})
	expect(t, r, http.StatusBadRequest, "draft with a malformed attachment id")
	if code := str(r.Body, "code"); code != "INVALID_ATTACHMENT_ID" {
		t.Fatalf("draft with a malformed attachment id: code %q, want INVALID_ATTACHMENT_ID: %s", code, r.Raw)
	}
}
