//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
)

// legacyOrganizerSession signs, with the JWT_SECRET of the product up, a session that carries
// the global role organizer, as the api issued them before #642: the account behind it is a
// participant now, but the token stays valid until it expires (DEC-21).
func legacyOrganizerSession(t *testing.T, u user) string {
	t.Helper()
	if err := auth.SetSecret(env("JWT_SECRET", "openparallax-local-dev-secret-no-usar-en-produccion")); err != nil {
		t.Fatalf("jwt secret: %v", err)
	}
	token, err := auth.GenerateToken(uuid.MustParse(u.ID), u.Email, participant.Role("organizer"))
	if err != nil {
		t.Fatalf("sign the organizer session: %v", err)
	}
	return token
}

// eventInVoting takes an event of author through registration (three participants with a
// proposal each) and opens voting, which creates the configuration and the assignments.
func eventInVoting(t *testing.T, author user) (eventID string, participants []user) {
	t.Helper()
	eventID = createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	participants = make([]user, 3)
	for i := range participants {
		p := participantSignUp(t, fmt.Sprintf("Evaluadora%d", i+1))
		registerIn(t, eventID, p)
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
		participants[i] = p
	}
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "voting", "estimated_end_date": date(14),
		"voting_config": map[string]any{"attachments_per_evaluator": 2},
	})
	expect(t, r, http.StatusOK, "open voting")
	return eventID, participants
}

// voteAll sends, for each participant, a ranking of what was assigned to them.
func voteAll(t *testing.T, eventID string, participants []user) {
	t.Helper()
	for _, p := range participants {
		r := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/participants/"+p.ID+"/assignment", p.Token, nil)
		expect(t, r, http.StatusOK, "assignment of "+p.Email)
		attachments, _ := field(r.Body, "assignment", "attachments").([]any)
		rankings := make([]map[string]any, 0, len(attachments))
		for i, a := range attachments {
			rankings = append(rankings, map[string]any{"attachment_id": str(a, "id"), "rank": i + 1})
		}
		r = do(t, http.MethodPost, "/api/v1/events/"+eventID+"/participants/"+p.ID+"/ranking-votes", p.Token,
			map[string]any{"assignment_id": str(r.Body, "assignment", "id"), "rankings": rankings})
		expect(t, r, http.StatusCreated, "ranking of "+p.Email)
	}
}

func expectForbidden(t *testing.T, r response, what string) {
	t.Helper()
	expect(t, r, http.StatusForbidden, what)
	if str(r.Body, "error") != "FORBIDDEN" || str(r.Body, "message") == "" {
		t.Fatalf("%s: want {error: FORBIDDEN, message}, got %s", what, r.Raw)
	}
}

// Configuring the voting, generating assignments and recalculating the results of an event are
// for its author and the administrators only: any other account gets 403, also a session issued
// with the old global role organizer, which still acts on events of its own.
func TestOwnerOnlyVotingOperations(t *testing.T) {
	t.Run("[VOT-12][VOT-E19][RES-06][642-AC-02] only the author or an admin configures, generates assignments and recalculates the results", testOwnerOnlyVotingOperations)
}

func testOwnerOnlyVotingOperations(t *testing.T) {
	author := signUp(t, "Autora")
	admin := logIn(t, adminEmail, seededPassword)
	stranger := signUp(t, "Ajena")
	// The account of an organizer from before #642: a participant now, holding an old session.
	formerOrganizer := signUp(t, "ExOrganizadora")
	legacyToken := legacyOrganizerSession(t, formerOrganizer)

	eventID, participants := eventInVoting(t, author)

	configure := func(token string) response {
		return do(t, http.MethodPost, "/api/v1/events/"+eventID+"/voting-config", token, map[string]any{
			"attachments_per_evaluator": 2,
		})
	}
	generate := func(token string) response {
		return do(t, http.MethodPost, "/api/v1/events/"+eventID+"/generate-assignments", token, nil)
	}
	recalculate := func(token string) response {
		return do(t, http.MethodPost, "/api/v1/events/"+eventID+"/distributed-results/recalculate", token, nil)
	}

	for who, token := range map[string]string{"another account": stranger.Token, "an organizer session": legacyToken} {
		expectForbidden(t, configure(token), who+" configures the voting")
		expectForbidden(t, generate(token), who+" generates assignments")
	}

	// The author and an admin get through the permission and reach the rules of the stage.
	for who, token := range map[string]string{"author": author.Token, "admin": admin.Token} {
		r := configure(token)
		expect(t, r, http.StatusConflict, who+" configures the voting in Votación")
		if str(r.Body, "code") != "CONFIG_EXISTS" {
			t.Fatalf("%s configures: want CONFIG_EXISTS, got %s", who, r.Raw)
		}
		r = generate(token)
		expect(t, r, http.StatusConflict, who+" generates assignments after opening the voting")
		if str(r.Body, "code") != "ASSIGNMENTS_EXIST" {
			t.Fatalf("%s generates: want ASSIGNMENTS_EXIST, got %s", who, r.Raw)
		}
	}

	voteAll(t, eventID, participants)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish results")

	for who, token := range map[string]string{"another account": stranger.Token, "an organizer session": legacyToken} {
		expectForbidden(t, recalculate(token), who+" recalculates the results")
	}
	for who, token := range map[string]string{"author": author.Token, "admin": admin.Token} {
		r := recalculate(token)
		expect(t, r, http.StatusOK, who+" recalculates the results")
		qualities, _ := field(r.Body, "data", "participant_qualities").(map[string]any)
		if len(qualities) != len(participants) {
			t.Fatalf("%s recalculates: want the quality of each of the %d evaluators, got %s", who, len(participants), r.Raw)
		}
	}

	// The organizer session still manages an event of its own.
	ownEvent := createEvent(t, formerOrganizer)
	r = do(t, http.MethodPost, "/api/v1/events/"+ownEvent+"/voting-config", legacyToken, map[string]any{
		"attachments_per_evaluator": 2,
	})
	if r.Status == http.StatusForbidden || r.Status == http.StatusUnauthorized {
		t.Fatalf("an organizer session refused on its own event: %d %s", r.Status, r.Raw)
	}
	if str(r.Body, "code") != "INVALID_EVENT_STAGE" {
		t.Fatalf("an organizer session on its own event: want the stage rule (INVALID_EVENT_STAGE), got %d %s", r.Status, r.Raw)
	}
}
