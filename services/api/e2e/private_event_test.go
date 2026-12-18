//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A private event is reached only by invitation: its invitation link or its list of invitees. To
// anyone else it does not exist, in every operation, its results included (#156).
func TestPrivateEvents(t *testing.T) {
	t.Run("[EVE-01][EVE-16][EVE-18][EVE-E22][EXP-01][EXP-02][EXP-03][INS-03][RES-05][NOT-13][EVE-19] a private event goes through its whole cycle reached only by its invitation link and its list, and to anyone else it looks missing", testPrivateEventCycle)
	t.Run("[EVE-17][EVE-E22] regenerating the link takes the access away from the old one, never from who registered", testRegenerateInvitationLink)
	t.Run("[NOT-13][NOT-11][EVE-18] the list added in creation gets the invitation when the registration opens, once per email", testInvitationOnOpening)
	t.Run("[INS-E24][INV-17] an admin sees a private event but registers only with an invitation", testAdminNeedsAnInvitation)
	t.Run("[EVE-E25][EVE-E27][EVE-E28] the visibility never changes, the list is edited only in creation and participation, and a public event has no invitations", testInvitationRefusals)
	t.Run("[156-AC-01] an event created without a visibility is public, as before, and shows in the list", testPublicByDefault)
}

// doWithCode makes the request with the invitation code of a private event (X-Invitation-Code).
func doWithCode(t *testing.T, method, path, token, code string, body any) response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, apiURL+path, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if code != "" {
		req.Header.Set("X-Invitation-Code", code)
	}
	return send(t, req, token)
}

// createPrivateEvent creates a private event as the web's wizard does and returns its id, name and
// invitation code.
func createPrivateEvent(t *testing.T, organizer user) (string, string, string) {
	t.Helper()
	name := unique("Evento privado e2e")
	r := do(t, http.MethodPost, "/api/v1/events", organizer.Token, map[string]any{
		"name":             name,
		"description":      "Evento privado creado por los tests end to end.",
		"start_date":       date(1),
		"end_date":         date(2),
		"max_participants": 10,
		"visibility":       "private",
	})
	expect(t, r, http.StatusCreated, "create a private event")
	if str(r.Body, "event", "visibility") != "private" || str(r.Body, "event", "invitation_code") == "" {
		t.Fatalf("a private event is born with its invitation code: %s", r.Raw)
	}
	return str(r.Body, "event", "id"), name, str(r.Body, "event", "invitation_code")
}

func openRegistrationOf(t *testing.T, eventID string, organizer user) {
	t.Helper()
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
}

func invite(t *testing.T, eventID string, organizer user, emails ...string) response {
	t.Helper()
	return do(t, http.MethodPost, "/api/v1/events/"+eventID+"/invitations", organizer.Token, map[string]any{"emails": emails})
}

// listedNames are the names of the public list for the search q, as who sees it.
func listedNames(t *testing.T, q, token string) []string {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/events?limit=100&q="+strings.ReplaceAll(q, " ", "%20"), token, nil)
	expect(t, r, http.StatusOK, "list events")
	items, _ := field(r.Body, "data").([]any)
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, str(it, "name"))
	}
	return names
}

func invitationSubject(name string) string {
	return fmt.Sprintf("Te invitaron al evento «%s»", name)
}

func testPrivateEventCycle(t *testing.T) {
	author := signUp(t, "AutoraPrivada")
	admin := logIn(t, adminEmail, seededPassword)
	eventID, name, code := createPrivateEvent(t, author)
	openRegistrationOf(t, eventID, author)
	missing := uuid.NewString()
	path := "/api/v1/events/" + eventID

	// Not in the public list nor in its counts, not even for its author or an admin (EXP-01).
	for who, token := range map[string]string{"anonymous": "", "author": author.Token, "admin": admin.Token} {
		if names := listedNames(t, name, token); len(names) != 0 {
			t.Fatalf("%s lists a private event: %v", who, names)
		}
	}

	// Without access, every operation answers like a missing event (EVE-E22, DEC-26).
	stranger := participantSignUp(t, "Ajena")
	for _, call := range everyEventCall(stranger) {
		got := call.on(t, eventID, stranger)
		want := call.on(t, missing, stranger)
		if got.Status != want.Status || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("%s on a private event without access: %d %s, a missing one %d %s", call.name, got.Status, got.Raw, want.Status, want.Raw)
		}
	}
	for _, p := range []string{"", "/share", "/distributed-results"} {
		got := do(t, http.MethodGet, path+p, "", nil)
		want := do(t, http.MethodGet, "/api/v1/events/"+missing+p, "", nil)
		if got.Status != http.StatusNotFound || !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("anonymous GET %s of a private event: %d %s", p, got.Status, got.Raw)
		}
	}

	// With the link, anyone sees it, without a session too, and without its code (EVE-16, EXP-02).
	r := doWithCode(t, http.MethodGet, path, "", code, nil)
	expect(t, r, http.StatusOK, "anonymous detail with the invitation code")
	if str(r.Body, "data", "visibility") != "private" || field(r.Body, "data", "invitation_code") != nil {
		t.Fatalf("the detail says private and never gives the code to a guest: %s", r.Raw)
	}
	r = doWithCode(t, http.MethodGet, path+"/share", "", code, nil)
	expect(t, r, http.StatusOK, "share data with the invitation code (EXP-03)")
	if strings.Contains(string(r.Raw), code) {
		t.Fatalf("the share data never carries the invitation code: %s", r.Raw)
	}
	r = do(t, http.MethodGet, path, author.Token, nil)
	expect(t, r, http.StatusOK, "author's detail")
	if str(r.Body, "data", "invitation_code") != code {
		t.Fatalf("the author sees the invitation code: %s", r.Raw)
	}

	// Two accounts register with the link (INS-03) and then reach it by themselves.
	var people []user
	for _, n := range []string{"InvitadaA", "InvitadaB"} {
		p := participantSignUp(t, n)
		r = doWithCode(t, http.MethodPost, path+"/register", p.Token, code, nil)
		expect(t, r, http.StatusCreated, "register with the invitation link")
		expect(t, do(t, http.MethodGet, path, p.Token, nil), http.StatusOK, "a registered participant sees the event without the code")
		people = append(people, p)
	}

	// The third one is on the list: the invitation email carries the event's common link, never
	// the code (NOT-13, DEC-57); with its verified email it sees the event and registers (EVE-18).
	listed := participantSignUp(t, "InvitadaPorEmail")
	expect(t, do(t, http.MethodGet, path, listed.Token, nil), http.StatusNotFound, "before being invited")
	r = invite(t, eventID, author, strings.ToUpper(listed.Email))
	expect(t, r, http.StatusOK, "invite by email")
	if added, _ := field(r.Body, "data").([]any); len(added) != 1 || field(added[0], "notified") != true {
		t.Fatalf("in participation the answer already shows the invitee as notified (EVE-19): %s", r.Raw)
	}
	text := mailTo(t, listed.Email, invitationSubject(name))
	if !strings.Contains(text, "/events/"+eventID) || strings.Contains(text, code) {
		t.Fatalf("the invitation carries the common link and never the code: %q", text)
	}
	r = do(t, http.MethodGet, path+"/invitations", author.Token, nil)
	expect(t, r, http.StatusOK, "list the invitees (EVE-19)")
	items, _ := field(r.Body, "data").([]any)
	if len(items) != 1 || str(items[0], "email") != listed.Email || field(items[0], "notified") != true {
		t.Fatalf("the list shows the invitee in lower case, notified: %s", r.Raw)
	}
	expect(t, do(t, http.MethodGet, path+"/invitations", stranger.Token, nil), http.StatusNotFound, "a stranger does not reach the list")
	expect(t, do(t, http.MethodGet, path+"/invitations", people[0].Token, nil), http.StatusForbidden, "a registered participant does not see the list (DEC-20)")
	expect(t, do(t, http.MethodGet, path, listed.Token, nil), http.StatusOK, "the invitee sees the event")
	registerIn(t, eventID, listed)
	people = append(people, listed)

	// Removing the email does not take the access away from who registered (EVE-18).
	r = do(t, http.MethodDelete, path+"/invitations/"+str(items[0], "id"), author.Token, nil)
	expect(t, r, http.StatusOK, "remove the invitee")
	expect(t, do(t, http.MethodGet, path, listed.Token, nil), http.StatusOK, "the invitee who registered keeps the access")

	// The whole cycle: proposals, voting and results, which only who has access sees (RES-05).
	for i, p := range people {
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i), fmt.Sprintf("Propuesta privada %d", i))
	}
	r = do(t, http.MethodPatch, path+"/stage", author.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14), "voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")
	e := conflictEvent{eventID: eventID, organizer: author, people: people}
	for i := range people {
		expect(t, e.rankAll(t, i), http.StatusCreated, "send the ranking")
	}
	r = do(t, http.MethodPatch, path+"/stage", author.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish the results")

	expect(t, doWithCode(t, http.MethodGet, path+"/distributed-results", "", code, nil), http.StatusOK, "results with the link, without a session")
	expect(t, do(t, http.MethodGet, path+"/distributed-results", people[0].Token, nil), http.StatusOK, "results for a registered participant")
	got := do(t, http.MethodGet, path+"/distributed-results", "", nil)
	want := do(t, http.MethodGet, "/api/v1/events/"+missing+"/distributed-results", "", nil)
	if got.Status != http.StatusNotFound || !bytes.Equal(got.Raw, want.Raw) {
		t.Fatalf("results of a private event without access look missing: %d %s", got.Status, got.Raw)
	}
	expect(t, do(t, http.MethodGet, path+"/distributed-results", stranger.Token, nil), http.StatusNotFound, "results for a stranger")
}

func testRegenerateInvitationLink(t *testing.T) {
	author := signUp(t, "AutoraEnlace")
	eventID, _, code := createPrivateEvent(t, author)
	openRegistrationOf(t, eventID, author)
	path := "/api/v1/events/" + eventID
	registered := participantSignUp(t, "ConEnlace")
	expect(t, doWithCode(t, http.MethodPost, path+"/register", registered.Token, code, nil), http.StatusCreated, "register with the link")

	r := do(t, http.MethodPost, path+"/invitation-code", author.Token, nil)
	expect(t, r, http.StatusOK, "regenerate the link")
	fresh := str(r.Body, "data", "invitation_code")
	if fresh == "" || fresh == code {
		t.Fatalf("the code changes when regenerated (156-AC-02): %s", r.Raw)
	}
	expect(t, doWithCode(t, http.MethodGet, path, "", code, nil), http.StatusNotFound, "the old link")
	late := participantSignUp(t, "Tardia")
	expect(t, doWithCode(t, http.MethodPost, path+"/register", late.Token, code, nil), http.StatusNotFound, "register with the old link")
	expect(t, doWithCode(t, http.MethodGet, path, "", fresh, nil), http.StatusOK, "the new link")
	expect(t, do(t, http.MethodGet, path, registered.Token, nil), http.StatusOK, "who registered keeps the access")
	other := participantSignUp(t, "OtraCuenta")
	expect(t, do(t, http.MethodPost, path+"/invitation-code", other.Token, nil), http.StatusNotFound, "a stranger cannot regenerate it")
}

func testInvitationOnOpening(t *testing.T) {
	author := signUp(t, "AutoraLista")
	eventID, name, _ := createPrivateEvent(t, author)
	early := strings.ToLower(unique("lista")) + "@example.com"
	expect(t, invite(t, eventID, author, early), http.StatusOK, "invite in creation")
	if n := mailCount(t, early, invitationSubject(name)); n != 0 {
		t.Fatalf("an invitation in creation is not sent yet: %d", n)
	}
	openRegistrationOf(t, eventID, author)
	mailTo(t, early, invitationSubject(name))

	// Added again, or with another one, it is not sent twice.
	later := strings.ToLower(unique("lista-tarde")) + "@example.com"
	expect(t, invite(t, eventID, author, early, later), http.StatusOK, "invite again in participation")
	mailTo(t, later, invitationSubject(name))
	if n := mailCount(t, early, invitationSubject(name)); n != 1 {
		t.Fatalf("an email gets the invitation once: %d", n)
	}
}

func testAdminNeedsAnInvitation(t *testing.T) {
	author := signUp(t, "AutoraAdmin")
	admin := logIn(t, adminEmail, seededPassword)
	eventID, _, code := createPrivateEvent(t, author)
	openRegistrationOf(t, eventID, author)
	path := "/api/v1/events/" + eventID

	r := do(t, http.MethodGet, path, admin.Token, nil)
	expect(t, r, http.StatusOK, "an admin sees a private event")
	if str(r.Body, "data", "invitation_code") != code {
		t.Fatalf("an admin sees the invitation code (EVE-16): %s", r.Raw)
	}
	r = do(t, http.MethodPost, path+"/register", admin.Token, nil)
	expect(t, r, http.StatusForbidden, "an admin registers without an invitation")
	if str(r.Body, "code") != "NOT_INVITED" {
		t.Fatalf("want NOT_INVITED, got %s", r.Raw)
	}
	expect(t, do(t, http.MethodGet, path+"/invitations", admin.Token, nil), http.StatusOK, "an admin manages the invitees")
}

func testInvitationRefusals(t *testing.T) {
	author := signUp(t, "AutoraRechazos")
	eventID, _, _ := createPrivateEvent(t, author)
	path := "/api/v1/events/" + eventID

	r := do(t, http.MethodPatch, path, author.Token, map[string]any{"visibility": "public"})
	expect(t, r, http.StatusBadRequest, "edit the visibility")
	if str(r.Body, "code") != "VISIBILITY_NOT_EDITABLE" || str(r.Body, "details") == "" {
		t.Fatalf("want VISIBILITY_NOT_EDITABLE with the detail, got %s", r.Raw)
	}
	r = do(t, http.MethodGet, path, author.Token, nil)
	if str(r.Body, "data", "visibility") != "private" {
		t.Fatalf("the visibility did not change: %s", r.Raw)
	}

	r = invite(t, eventID, author, "no-es-un-email")
	expect(t, r, http.StatusBadRequest, "invite something that is not an email")

	r = do(t, http.MethodPatch, path+"/cancel", author.Token, nil)
	expect(t, r, http.StatusOK, "cancel")
	r = invite(t, eventID, author, strings.ToLower(unique("cancelado"))+"@example.com")
	expect(t, r, http.StatusConflict, "invite in a cancelled event")
	if str(r.Body, "code") != "INVALID_INVITATION_STAGE" || field(r.Body, "is_cancelled") != true {
		t.Fatalf("want INVALID_INVITATION_STAGE, cancelled, got %s", r.Raw)
	}

	public := createEvent(t, author)
	r = do(t, http.MethodPost, "/api/v1/events/"+public+"/invitation-code", author.Token, nil)
	expect(t, r, http.StatusConflict, "regenerate the link of a public event")
	if str(r.Body, "code") != "EVENT_NOT_PRIVATE" {
		t.Fatalf("want EVENT_NOT_PRIVATE, got %s", r.Raw)
	}
	r = invite(t, public, author, strings.ToLower(unique("publico"))+"@example.com")
	expect(t, r, http.StatusConflict, "invite to a public event")
}

func testPublicByDefault(t *testing.T) {
	author := signUp(t, "AutoraPublica")
	name := unique("Evento publico e2e")
	eventID := createEventNamed(t, author, name)
	openRegistrationOf(t, eventID, author)
	r := do(t, http.MethodGet, "/api/v1/events/"+eventID, "", nil)
	expect(t, r, http.StatusOK, "anyone sees a public event")
	if str(r.Body, "data", "visibility") != "public" || field(r.Body, "data", "invitation_code") != nil {
		t.Fatalf("an event is public by default, without a code: %s", r.Raw)
	}
	if names := listedNames(t, name, ""); len(names) != 1 {
		t.Fatalf("a public event shows in the list: %v", names)
	}
}
