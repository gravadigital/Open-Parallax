//go:build e2e

package e2e

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// An event in creation exists only for its author and the administrators: to anyone else, every
// operation over HTTP answers exactly what it answers for an event that does not exist, before the
// permission and the stage. Only its name stays taken.
func TestHiddenEventLooksMissing(t *testing.T) {
	t.Run("[EVE-E22][EVE-E20][INS-E18][INS-E7][INS-08][VOT-10][VOT-E7][VOT-E10][RES-E1][EVE-04][EVE-E7] another's event in creation answers like a missing one in every operation; only its name stays taken", testHiddenEventLooksMissing)
}

// eventCall is one operation on an event, as a caller makes it.
type eventCall struct {
	name, method, path string
	body               any
	upload             bool
}

func (c eventCall) on(t *testing.T, eventID string, caller user) response {
	t.Helper()
	if c.upload {
		return send(t, uploadRequest(t, eventID, caller, "propuesta.txt", "Propuesta"), caller.Token)
	}
	return do(t, c.method, "/api/v1/events/"+eventID+c.path, caller.Token, c.body)
}

// managementCalls is how many of everyEventCall's operations, the first ones, are management.
const managementCalls = 17

// everyEventCall is every operation on an event of the contract that a user other than its
// author can attempt, with the participant id of the caller where the path has one.
func everyEventCall(caller user) []eventCall {
	p := "/participants/" + caller.ID
	ranking := map[string]any{
		"assignment_id": uuid.NewString(),
		"rankings":      []map[string]any{{"attachment_id": uuid.NewString(), "rank": 1}},
	}
	return []eventCall{
		// Management: the author or an administrator only.
		{name: "edit", method: http.MethodPatch, path: "", body: map[string]any{"description": "Otra descripción del evento."}},
		{name: "change the stage", method: http.MethodPatch, path: "/stage", body: map[string]any{"stage": "participation", "estimated_end_date": date(7)}},
		{name: "change the deadline", method: http.MethodPatch, path: "/estimated-end-date", body: map[string]any{"stage": "participation", "estimated_end_date": date(9)}},
		{name: "cancel", method: http.MethodPatch, path: "/cancel"},
		{name: "pause", method: http.MethodPatch, path: "/pause", body: map[string]any{"paused": true}},
		{name: "remind", method: http.MethodPost, path: "/reminders", body: map[string]any{"type": "file"}},
		{name: "list participants", method: http.MethodGet, path: "/participants"},
		{name: "voting preview", method: http.MethodGet, path: "/voting-config/preview"},
		{name: "voting configuration", method: http.MethodGet, path: "/voting-config"},
		{name: "configure the voting", method: http.MethodPost, path: "/voting-config", body: map[string]any{"attachments_per_evaluator": 2}},
		{name: "generate assignments", method: http.MethodPost, path: "/generate-assignments"},
		{name: "recalculate results", method: http.MethodPost, path: "/distributed-results/recalculate"},
		{name: "voting progress", method: http.MethodGet, path: "/voting-statistics"},
		{name: "regenerate the invitation link", method: http.MethodPost, path: "/invitation-code"},
		{name: "list the invitees", method: http.MethodGet, path: "/invitations"},
		{name: "invite", method: http.MethodPost, path: "/invitations", body: map[string]any{"emails": []string{"invitada@example.com"}}},
		{name: "remove an invitee", method: http.MethodDelete, path: "/invitations/" + uuid.NewString()},
		// Anyone with a session, or anyone at all.
		{name: "detail", method: http.MethodGet, path: ""},
		{name: "share", method: http.MethodGet, path: "/share"},
		{name: "register", method: http.MethodPost, path: "/register"},
		{name: "upload a proposal", upload: true},
		{name: "list proposals", method: http.MethodGet, path: "/attachments"},
		{name: "assignment", method: http.MethodGet, path: p + "/assignment"},
		{name: "send the ranking", method: http.MethodPost, path: p + "/ranking-votes", body: ranking},
		{name: "results", method: http.MethodGet, path: "/distributed-results"},
	}
}

func testHiddenEventLooksMissing(t *testing.T) {
	author := signUp(t, "Autora")
	stranger := participantSignUp(t, "Curiosa")
	admin := logIn(t, adminEmail, seededPassword)
	name := unique("Evento oculto")
	hidden := createEventNamed(t, author, name)
	missing := uuid.NewString()

	// Every operation answers the hidden event exactly like a missing one: the same status and the
	// same body, before any permission or stage check.
	for _, call := range everyEventCall(stranger) {
		got := call.on(t, hidden, stranger)
		want := call.on(t, missing, stranger)
		if got.Status != http.StatusNotFound || str(got.Body, "code") != "EVENT_NOT_FOUND" {
			t.Errorf("%s on another's event in creation: want 404 EVENT_NOT_FOUND, got %d %s", call.name, got.Status, got.Raw)
		}
		if got.Status != want.Status || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("%s: a hidden event answers %d %s, a missing one %d %s", call.name, got.Status, got.Raw, want.Status, want.Raw)
		}
	}
	// The vote draft never looks the event up: a hidden event, like a missing one, has no
	// assignment, and both answer the same 404 ASSIGNMENT_NOT_FOUND (EVE-E22, VOT-E9).
	draft := "/participants/" + stranger.ID + "/vote-draft"
	for _, method := range []string{http.MethodPut, http.MethodGet} {
		var body any
		if method == http.MethodPut {
			body = map[string]any{"rankings": []map[string]any{{"attachment_id": uuid.NewString(), "rank": 1}}}
		}
		got := do(t, method, "/api/v1/events/"+hidden+draft, stranger.Token, body)
		want := do(t, method, "/api/v1/events/"+missing+draft, stranger.Token, body)
		if got.Status != http.StatusNotFound || str(got.Body, "code") != "ASSIGNMENT_NOT_FOUND" || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("%s vote draft: a hidden event answers %d %s, a missing one %d %s", method, got.Status, got.Raw, want.Status, want.Raw)
		}
	}

	// The event is checked before the permission: acting for another participant on a hidden or
	// missing event answers the 404, not the INS-E18 refusal.
	someoneElse := user{ID: uuid.NewString(), Email: stranger.Email, Token: stranger.Token}
	for _, call := range everyEventCall(someoneElse) {
		if call.name != "upload a proposal" && call.name != "assignment" && call.name != "send the ranking" {
			continue
		}
		got := call.on(t, hidden, someoneElse)
		want := call.on(t, missing, someoneElse)
		if got.Status != http.StatusNotFound || str(got.Body, "code") != "EVENT_NOT_FOUND" || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("%s for another participant: a hidden event answers %d %s, a missing one %d %s", call.name, got.Status, got.Raw, want.Status, want.Raw)
		}
	}

	// Without a session, the public operations too.
	for _, path := range []string{"", "/share", "/distributed-results"} {
		got := do(t, http.MethodGet, "/api/v1/events/"+hidden+path, "", nil)
		want := do(t, http.MethodGet, "/api/v1/events/"+missing+path, "", nil)
		if got.Status != http.StatusNotFound || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("anonymous GET %s: a hidden event answers %d %s, a missing one %d %s", path, got.Status, got.Raw, want.Status, want.Raw)
		}
	}

	// The author and an administrator see it: the stage rules answer, not a 404.
	for who, caller := range map[string]user{"author": author, "admin": admin} {
		r := do(t, http.MethodGet, "/api/v1/events/"+hidden+"/distributed-results", caller.Token, nil)
		expect(t, r, http.StatusForbidden, who+" asks for the results of an event in creation")
		if str(r.Body, "current_stage") != "creation" {
			t.Fatalf("%s asks for the results: want the stage, got %s", who, r.Raw)
		}
		r = do(t, http.MethodGet, "/api/v1/events/"+hidden+"/participants", caller.Token, nil)
		expect(t, r, http.StatusOK, who+" lists the participants of an event in creation")
	}

	// Its name stays taken: the only signal left that it exists (EVE-04, EVE-E7).
	r := do(t, http.MethodPost, "/api/v1/events", stranger.Token, map[string]any{
		"name": name, "description": "Otro evento con el mismo nombre.", "start_date": date(1), "end_date": date(2),
	})
	expect(t, r, http.StatusConflict, "create an event with the name of a hidden one")
	if str(r.Body, "code") != "DUPLICATE_EVENT_NAME" {
		t.Fatalf("create with a hidden event's name: want DUPLICATE_EVENT_NAME, got %s", r.Raw)
	}

	// Once registration opens the event can be seen: management answers 403 (EVE-E20) and the
	// stage rules answer with the stage.
	r = do(t, http.MethodPatch, "/api/v1/events/"+hidden+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	for _, call := range everyEventCall(stranger)[:managementCalls] {
		got := call.on(t, hidden, stranger)
		expectForbidden(t, got, call.name+" on a visible event of another")
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+hidden+"/participants/"+someoneElse.ID+"/assignment", stranger.Token, nil)
	expectForbidden(t, r, "assignment of another participant on a visible event (INS-E18)")
	r = do(t, http.MethodGet, "/api/v1/events/"+hidden+"/participants/"+stranger.ID+"/assignment", stranger.Token, nil)
	expect(t, r, http.StatusBadRequest, "assignment in participation")
	if str(r.Body, "current_stage") != "participation" {
		t.Fatalf("assignment in participation: want the stage (VOT-E7), got %s", r.Raw)
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+hidden+"/distributed-results", "", nil)
	expect(t, r, http.StatusForbidden, "results in participation")
	if str(r.Body, "current_stage") != "participation" {
		t.Fatalf("results in participation: want the stage (RES-E1), got %s", r.Raw)
	}
	// The voting progress is management (VOT-10, DEC-29): without a session it is refused before
	// anything else; another account gets the event's absence or its own lack of permission.
	r = do(t, http.MethodGet, "/api/v1/events/"+hidden+"/voting-statistics", "", nil)
	expect(t, r, http.StatusUnauthorized, "voting progress of a visible event without a session (VOT-10)")
	r = do(t, http.MethodGet, "/api/v1/events/"+missing+"/voting-statistics", stranger.Token, nil)
	expect(t, r, http.StatusNotFound, "voting progress of a missing event (VOT-10)")
	r = do(t, http.MethodGet, "/api/v1/events/not-a-uuid/voting-statistics", stranger.Token, nil)
	expect(t, r, http.StatusBadRequest, "voting progress with a malformed id (EVE-E21)")
	r = do(t, http.MethodGet, "/api/v1/events/"+missing+"/attachments", stranger.Token, nil)
	expect(t, r, http.StatusNotFound, "proposals of a missing event (INS-08)")
}
