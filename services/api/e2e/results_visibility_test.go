//go:build e2e

package e2e

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// Who did not evaluate is not public: whoever is not the event's author, an admin or the
// proposal's owner gets only G′, where an excluded proposal is only "without position".
func TestResultsVisibility(t *testing.T) {
	t.Run("[RES-05][DEC-29][DEC-28][DEC-04] an excluded proposal is only without position for the public and the other participants; its owner, the author and the admins see why", testExcludedProposalVisibility)
}

func testExcludedProposalVisibility(t *testing.T) {
	v := openVoting(t)
	// Two of three send their ranking: the third one's proposal received votes and is excluded
	// (the default sanction).
	v.sendRanking(t, v.participants[0])
	v.sendRanking(t, v.participants[1])
	r := do(t, http.MethodPatch, "/api/v1/events/"+v.eventID+"/stage", v.organizer.Token, map[string]any{"stage": "results"})
	expect(t, r, http.StatusOK, "publish the results")
	nonEvaluator := v.participants[2]
	admin := logIn(t, adminEmail, seededPassword)
	outsider := signUp(t, "Curioso")

	results := func(token, who string) (map[string]any, string) {
		t.Helper()
		r := do(t, http.MethodGet, "/api/v1/events/"+v.eventID+"/distributed-results", token, nil)
		expect(t, r, http.StatusOK, "results as "+who)
		data, _ := field(r.Body, "data").(map[string]any)
		return data, string(r.Raw)
	}
	rowOf := func(data map[string]any, owner string) map[string]any {
		t.Helper()
		ranking, _ := data["adjusted_ranking"].([]any)
		if len(ranking) != 3 {
			t.Fatalf("adjusted_ranking has %d rows, want 3: %v", len(ranking), ranking)
		}
		for _, row := range ranking {
			if m, _ := row.(map[string]any); m["participant_id"] == owner {
				return m
			}
		}
		t.Fatalf("no row of %s in %v", owner, ranking)
		return nil
	}

	for _, viewer := range []user{{}, outsider, v.participants[0]} {
		who := "a visitor without a session"
		if viewer.Token != "" {
			who = viewer.Email
		}
		data, raw := results(viewer.Token, who)
		if _, ok := data["global_ranking"]; ok {
			t.Fatalf("%s receives G: %s", who, raw)
		}
		if _, ok := data["total_votes"]; ok {
			t.Fatalf("%s receives the total of evaluations: %s", who, raw)
		}
		if data["total_participants"] != float64(3) {
			t.Fatalf("%s does not receive the number of participants: %s", who, raw)
		}
		for _, word := range []string{`"excluded`, `"unevaluated`, `"non_evaluator`} {
			if strings.Contains(raw, word) {
				t.Fatalf("%s receives %s: %s", who, word, raw)
			}
		}
		ranking, _ := data["adjusted_ranking"].([]any)
		// Only the viewer's own proposal comes with its adjustment and its position in G (DEC-04).
		for _, row := range ranking {
			m, _ := row.(map[string]any)
			if viewer.ID != "" && m["participant_id"] == viewer.ID {
				continue
			}
			for _, key := range []string{"adjustment", "adjustment_reason", "global_rank"} {
				if _, ok := m[key]; ok {
					t.Fatalf("%s receives %s of another's proposal: %v", who, key, m)
				}
			}
		}
		last, _ := ranking[len(ranking)-1].(map[string]any)
		if last["participant_id"] != nonEvaluator.ID {
			t.Fatalf("for %s the proposal without position is not last: %v", who, ranking)
		}
		keys := make([]string, 0, len(last))
		for k := range last {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if got := strings.Join(keys, ","); got != "adjusted_rank,attachment_id,filename,participant_id,participant_name" {
			t.Fatalf("for %s the proposal without position carries %s", who, got)
		}
		if last["adjusted_rank"] != float64(0) {
			t.Fatalf("for %s the proposal without position has a position: %v", who, last)
		}
		for _, row := range ranking[:len(ranking)-1] {
			m, _ := row.(map[string]any)
			if m["adjusted_rank"] == float64(0) || m["mbc_score"] == nil || m["vote_count"] == nil {
				t.Fatalf("for %s a ranked proposal lost its position, score or votes: %v", who, m)
			}
		}
	}

	// Its owner sees that it was excluded and why.
	data, _ := results(nonEvaluator.Token, "the owner")
	own := rowOf(data, nonEvaluator.ID)
	if own["excluded"] != true || own["adjustment_reason"] != "non_evaluator" || own["vote_count"] == nil {
		t.Fatalf("the owner does not see why their proposal is out of the ranking: %v", own)
	}
	if _, ok := data["global_ranking"]; ok {
		t.Fatal("the owner receives the whole G")
	}

	for who, token := range map[string]string{"the author": v.organizer.Token, "an admin": admin.Token} {
		data, raw := results(token, who)
		if g, _ := data["global_ranking"].([]any); len(g) != 3 {
			t.Fatalf("%s does not receive G: %s", who, raw)
		}
		if _, ok := data["total_votes"]; !ok {
			t.Fatalf("%s does not receive the total of evaluations: %s", who, raw)
		}
		row := rowOf(data, nonEvaluator.ID)
		if row["excluded"] != true || row["adjustment_reason"] != "non_evaluator" {
			t.Fatalf("%s does not see why the proposal is out of the ranking: %v", who, row)
		}
	}
}
