//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// The identifiers of the URL are checked before anything else: a missing or malformed event id
// answers 400 INVALID_EVENT_ID on the participant's own operations, before the event is looked
// up, before the permission and before the stage (EVE-E21); a well-formed id of a missing event
// still answers 404 (EVE-E22).
func TestIdentifierFormatComesFirst(t *testing.T) {
	t.Run("[EVE-E21][VOT-E14] a missing or malformed event id answers 400 INVALID_EVENT_ID on the participant's own operations, for them and for anyone else", testEventIDFormatComesFirst)
	t.Run("[EVE-E21][INS-E18] a malformed participant id answers 400 BAD_REQUEST before a missing event is looked up", testParticipantIDFormatBeforeTheEvent)
	t.Run("[EVE-E21] the voting configuration preview answers a malformed event id with 400 from the identifier, for the author and an admin", testPreviewMalformedEventID)
}

// votingEvent creates an event in voting with three participants that uploaded a proposal.
func votingEvent(t *testing.T) (author user, eventID string, participants []user) {
	t.Helper()
	author = signUp(t, "Autora")
	eventID = createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	participants = make([]user, 3)
	for i := range participants {
		p := participantSignUp(t, fmt.Sprintf("Formato%d", i+1))
		registerIn(t, eventID, p)
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
		participants[i] = p
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14),
		"voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")
	return author, eventID, participants
}

func testEventIDFormatComesFirst(t *testing.T) {
	_, _, participants := votingEvent(t)
	me, other := participants[0], participants[1]
	admin := logIn(t, adminEmail, seededPassword)

	invalid := func(r response, what string) {
		t.Helper()
		expect(t, r, http.StatusBadRequest, what)
		if code := str(r.Body, "code"); code != "INVALID_EVENT_ID" {
			t.Fatalf("%s: code %q, want INVALID_EVENT_ID: %s", what, code, r.Raw)
		}
	}

	callers := map[string]user{"the participant": me, "another participant": other, "an admin": admin}
	for _, id := range []string{"not-a-uuid", ""} {
		for who, caller := range callers {
			base := "/api/v1/events/" + id + "/participants/" + me.ID
			ctx := fmt.Sprintf("event id %q, %s", id, who)
			invalid(do(t, http.MethodGet, base+"/assignment", caller.Token, nil), "assignment, "+ctx)
			invalid(do(t, http.MethodPost, base+"/ranking-votes", caller.Token, map[string]any{
				"assignment_id": uuid.NewString(),
				"rankings":      []map[string]any{{"attachment_id": uuid.NewString(), "rank": 1}},
			}), "ranking, "+ctx)
			invalid(do(t, http.MethodPut, base+"/vote-draft", caller.Token, map[string]any{
				"rankings": []map[string]any{{"attachment_id": uuid.NewString(), "rank": 1}},
			}), "save draft, "+ctx)
			invalid(do(t, http.MethodGet, base+"/vote-draft", caller.Token, nil), "view draft, "+ctx)
			invalid(send(t, uploadRequest(t, id, me, "otra.txt", "Otra propuesta"), caller.Token), "upload, "+ctx)
		}
	}

	// A well-formed id of a missing event is still a 404, after the format (EVE-E22).
	r := do(t, http.MethodGet, "/api/v1/events/"+uuid.NewString()+"/participants/"+me.ID+"/assignment", me.Token, nil)
	expect(t, r, http.StatusNotFound, "assignment of a missing event")
	if code := str(r.Body, "code"); code != "EVENT_NOT_FOUND" {
		t.Fatalf("assignment of a missing event: code %q, want EVENT_NOT_FOUND: %s", code, r.Raw)
	}
}

func testParticipantIDFormatBeforeTheEvent(t *testing.T) {
	caller := participantSignUp(t, "FormatoParticipante")
	missing := "/api/v1/events/" + uuid.NewString() + "/participants/not-a-uuid"
	for what, r := range map[string]response{
		"assignment": do(t, http.MethodGet, missing+"/assignment", caller.Token, nil),
		"ranking":    do(t, http.MethodPost, missing+"/ranking-votes", caller.Token, map[string]any{}),
		"view draft": do(t, http.MethodGet, missing+"/vote-draft", caller.Token, nil),
	} {
		expect(t, r, http.StatusBadRequest, what+" with a malformed participant id on a missing event")
		if code := str(r.Body, "error"); code != "BAD_REQUEST" {
			t.Fatalf("%s with a malformed participant id on a missing event: error %q, want BAD_REQUEST: %s", what, code, r.Raw)
		}
	}
}

func testPreviewMalformedEventID(t *testing.T) {
	author := signUp(t, "AutoraVistaPrevia")
	admin := logIn(t, adminEmail, seededPassword)
	path := "/api/v1/events/not-a-uuid/voting-config/preview"

	r := do(t, http.MethodGet, path, author.Token, nil)
	expect(t, r, http.StatusBadRequest, "preview with a malformed event id, author")
	if code := str(r.Body, "error"); code != "BAD_REQUEST" {
		t.Fatalf("preview with a malformed event id, author: error %q, want BAD_REQUEST: %s", code, r.Raw)
	}
	r = do(t, http.MethodGet, path, admin.Token, nil)
	expect(t, r, http.StatusBadRequest, "preview with a malformed event id, admin")
	if code := str(r.Body, "code"); code != "INVALID_EVENT_ID" {
		t.Fatalf("preview with a malformed event id, admin: code %q, want INVALID_EVENT_ID: %s", code, r.Raw)
	}
}

// The internal operation to remove a participant from an event was never published: removing a
// registered participant finds no operation, and no answer of the api carries MISSING_PARAMETERS.
func TestRemovingAParticipantIsNotAnOperation(t *testing.T) {
	t.Run("[715-AC-01] removing a registered participant from an event finds no operation", func(t *testing.T) {
		author, eventID, participants := votingEvent(t)
		admin := logIn(t, adminEmail, seededPassword)
		for _, caller := range []user{author, admin} {
			for _, participantID := range []string{participants[0].ID, ""} {
				r := do(t, http.MethodDelete, "/api/v1/events/"+eventID+"/participants/"+participantID, caller.Token, nil)
				expect(t, r, http.StatusNotFound, "remove participant "+fmt.Sprintf("%q", participantID))
				if code := str(r.Body, "code"); code == "MISSING_PARAMETERS" {
					t.Fatalf("remove participant: answered MISSING_PARAMETERS: %s", r.Raw)
				}
			}
		}
		r := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/participants", author.Token, nil)
		expect(t, r, http.StatusOK, "participants of the event")
		if items, _ := field(r.Body, "data", "participants").([]any); len(items) != len(participants) {
			t.Fatalf("the participants are still registered: %s", r.Raw)
		}
	})
}
