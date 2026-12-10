//go:build e2e

package e2e

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// The public voting progress, read without a session during the voting: it reports how far the
// voting went and who sent their ranking, never the quality of the evaluators (DEC-04).
func TestVotingProgress(t *testing.T) {
	t.Run("[VOT-10] anyone without a session sees the voting progress, without the quality of the evaluators", testVotingProgressWithoutQuality)
}

func testVotingProgressWithoutQuality(t *testing.T) {
	v := openVoting(t)
	v.sendRanking(t, v.participants[0])

	r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/voting-statistics", "", nil)
	expect(t, r, http.StatusOK, "voting progress without a session")

	data, _ := field(r.Body, "data").(map[string]any)
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{
		"attachments_with_votes", "completed_assignments", "completion_rate", "event_id",
		"participant_voting_status", "total_assignments", "total_votes", "unique_voters",
	}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("voting progress fields: got %v, want %v", keys, want)
	}
	if strings.Contains(string(r.Raw), "quality") {
		t.Fatalf("the voting progress reports a quality: %s", r.Raw)
	}
	if got := data["total_assignments"]; got != float64(3) {
		t.Fatalf("total_assignments: got %v, want 3", got)
	}
	if got := data["completed_assignments"]; got != float64(1) {
		t.Fatalf("completed_assignments: got %v, want 1", got)
	}
	status, _ := data["participant_voting_status"].(map[string]any)
	if status[v.participants[0].ID] != true || status[v.participants[1].ID] != false {
		t.Fatalf("participant_voting_status: %v", status)
	}
}
