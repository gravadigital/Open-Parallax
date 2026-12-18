//go:build e2e

package e2e

import (
	"net/http"
	"testing"
)

// Editing an event writes only the fields of the edit: the pause, the cancellation, the stage and
// the close stay as they were (#748).
func TestEventEditKeepsTheRestOfTheEvent(t *testing.T) {
	t.Run("[EVE-05] editing a paused and cancelled event in participation saves the data and keeps the stage, the close, the pause and the cancellation", testEditInParticipationKeepsTheRest)
	t.Run("[EVE-05][EVE-E9] in voting only the cover color is edited, and the stage, the pause and the cancellation stay", testEditInVotingKeepsTheRest)
}

func eventData(t *testing.T, eventID string, author user) map[string]any {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/events/"+eventID, author.Token, nil)
	expect(t, r, http.StatusOK, "read the event")
	data, _ := r.Body["data"].(map[string]any)
	return data
}

func pauseAndCancel(t *testing.T, eventID string, author user) {
	t.Helper()
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/pause", author.Token, map[string]any{"paused": true})
	expect(t, r, http.StatusOK, "pause the event")
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/cancel", author.Token, nil)
	expect(t, r, http.StatusOK, "cancel the event")
}

func testEditInParticipationKeepsTheRest(t *testing.T) {
	author := signUp(t, "Organizadora")
	eventID := createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	pauseAndCancel(t, eventID, author)

	name := unique("Evento editado e2e")
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID, author.Token, map[string]any{
		"name": name, "description": "Descripción editada por los tests end to end.", "cover_color": "mint",
	})
	expect(t, r, http.StatusOK, "edit the event")

	got := eventData(t, eventID, author)
	for key, want := range map[string]any{
		"name": name, "description": "Descripción editada por los tests end to end.", "cover_color": "mint",
		"stage": "participation", "participation_estimated_end_date": date(7), "is_paused": true, "is_cancelled": true,
	} {
		if got[key] != want {
			t.Fatalf("%s = %v after the edit, want %v (%v)", key, got[key], want, got)
		}
	}
}

func testEditInVotingKeepsTheRest(t *testing.T) {
	author := signUp(t, "Organizadora")
	eventID, _ := eventInVoting(t, author)
	pauseAndCancel(t, eventID, author)
	before := eventData(t, eventID, author)

	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID, author.Token, map[string]any{"cover_color": "peach"})
	expect(t, r, http.StatusOK, "edit the cover color in voting")

	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID, author.Token, map[string]any{"name": unique("Otro nombre")})
	expect(t, r, http.StatusConflict, "edit the name in voting")
	if str(r.Body, "code") != "INVALID_UPDATE_STAGE" || str(r.Body, "current_stage") != "voting" {
		t.Fatalf("want INVALID_UPDATE_STAGE with current_stage voting, got %s", r.Raw)
	}

	got := eventData(t, eventID, author)
	for key, want := range map[string]any{
		"name": before["name"], "cover_color": "peach", "stage": "voting",
		"voting_estimated_end_date": date(14), "is_paused": true, "is_cancelled": true,
	} {
		if got[key] != want {
			t.Fatalf("%s = %v after the edits, want %v (%v)", key, got[key], want, got)
		}
	}
}
