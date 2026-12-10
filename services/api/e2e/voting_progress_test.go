//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// The voting progress is management: only the event's author and the admins read its counts and
// who sent their ranking, never the quality of the evaluators (DEC-04, DEC-29).
func TestVotingProgress(t *testing.T) {
	t.Run("[VOT-10][DEC-29][ACC-E13][EVE-E20] only the author and the admins see the voting progress, without the quality of the evaluators", testVotingProgressOnlyForTheAuthor)
}

func testVotingProgressOnlyForTheAuthor(t *testing.T) {
	v := openVoting(t)
	v.sendRanking(t, v.participants[0])
	admin := logIn(t, adminEmail, seededPassword)
	outsider := signUp(t, "Curiosa")
	path := "/api/v1/events/" + v.eventID + "/voting-statistics"

	r := do(t, http.MethodGet, path, "", nil)
	expect(t, r, http.StatusUnauthorized, "voting progress without a session")
	for who, token := range map[string]string{
		"another account":           outsider.Token,
		"a participant who sent":    v.participants[0].Token,
		"a participant who did not": v.participants[1].Token,
	} {
		r := do(t, http.MethodGet, path, token, nil)
		expectForbidden(t, r, "voting progress as "+who)
		if strings.Contains(string(r.Raw), "completed") || strings.Contains(string(r.Raw), "total_votes") {
			t.Fatalf("the refusal to %s carries the progress: %s", who, r.Raw)
		}
	}

	for who, token := range map[string]string{"the author": v.organizer.Token, "an admin": admin.Token} {
		r := do(t, http.MethodGet, path, token, nil)
		expect(t, r, http.StatusOK, "voting progress as "+who)
		if strings.Contains(string(r.Raw), "quality") {
			t.Fatalf("the voting progress reports a quality to %s: %s", who, r.Raw)
		}
		data, _ := field(r.Body, "data").(map[string]any)
		if data["total_assignments"] != float64(3) || data["completed_assignments"] != float64(1) {
			t.Fatalf("voting progress counts for %s: %v", who, data)
		}
		status, _ := data["participant_voting_status"].(map[string]any)
		if status[v.participants[0].ID] != true || status[v.participants[1].ID] != false {
			t.Fatalf("participant_voting_status for %s: %v", who, data["participant_voting_status"])
		}
	}
}
