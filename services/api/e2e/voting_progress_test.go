//go:build e2e

package e2e

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// The public voting progress during the voting: anyone reads how far it went, never the quality of
// the evaluators (DEC-04); who sent their ranking only the event's author and the admins (DEC-27).
func TestVotingProgress(t *testing.T) {
	t.Run("[VOT-10][DEC-27] anyone sees the voting progress without the quality of the evaluators; who sent their ranking only the author and the admins", testVotingProgressWithoutQuality)
}

func testVotingProgressWithoutQuality(t *testing.T) {
	v := openVoting(t)
	v.sendRanking(t, v.participants[0])
	admin := logIn(t, adminEmail, seededPassword)
	outsider := signUp(t, "Curiosa")

	progress := func(token, who string) map[string]any {
		t.Helper()
		r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/voting-statistics", token, nil)
		expect(t, r, http.StatusOK, "voting progress as "+who)
		if strings.Contains(string(r.Raw), "quality") {
			t.Fatalf("the voting progress reports a quality to %s: %s", who, r.Raw)
		}
		data, _ := field(r.Body, "data").(map[string]any)
		if got := data["total_assignments"]; got != float64(3) {
			t.Fatalf("total_assignments for %s: got %v, want 3", who, got)
		}
		if got := data["completed_assignments"]; got != float64(1) {
			t.Fatalf("completed_assignments for %s: got %v, want 1", who, got)
		}
		return data
	}
	keysOf := func(data map[string]any) string {
		keys := make([]string, 0, len(data))
		for k := range data {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return strings.Join(keys, ",")
	}
	public := "attachments_with_votes,completed_assignments,completion_rate,event_id,total_assignments,total_votes,unique_voters"

	for who, token := range map[string]string{
		"a visitor without a session": "",
		"another account":             outsider.Token,
		"a participant who sent":      v.participants[0].Token,
		"a participant who did not":   v.participants[1].Token,
	} {
		if got := keysOf(progress(token, who)); got != public {
			t.Fatalf("voting progress fields for %s: got %v, want %v", who, got, public)
		}
	}
	for who, token := range map[string]string{"the author": v.organizer.Token, "an admin": admin.Token} {
		data := progress(token, who)
		status, _ := data["participant_voting_status"].(map[string]any)
		if status[v.participants[0].ID] != true || status[v.participants[1].ID] != false {
			t.Fatalf("participant_voting_status for %s: %v", who, data["participant_voting_status"])
		}
	}
}
