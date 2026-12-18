//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
)

// TestVotingCalibration proves through HTTP the bounds and defaults of the voting parameters
// (#655): the preview, the refusals of m and n outside their bounds, and an opening with an m
// below the recommended one.
func TestVotingCalibration(t *testing.T) {
	t.Run("[VOT-01][VOT-02][VOT-04][VOT-E5] the author sees the bounds, an m below the recommended one opens the voting with the defaults, and n above its cap is refused", testVotingCalibration)
}

func testVotingCalibration(t *testing.T) {
	author := signUp(t, "Autora")
	eventID := createEvent(t, author)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	for i := 0; i < 5; i++ {
		p := participantSignUp(t, fmt.Sprintf("Evaluadora%d", i+1))
		registerIn(t, eventID, p)
		upload(t, eventID, p, fmt.Sprintf("propuesta-%d.txt", i+1), fmt.Sprintf("Propuesta número %d", i+1))
	}

	// [VOT-01] With k = 5: m from min(3, k − 1) = 3 to 4, recommended min(8, k − 1) = 4, and n
	// at most max(1, ⌊5/10⌋) = 1 for every m.
	r = do(t, http.MethodGet, "/api/v1/events/"+eventID+"/voting-config/preview", author.Token, nil)
	expect(t, r, http.StatusOK, "voting preview")
	for key, want := range map[string]float64{"min_m": 3, "max_m": 4, "recommended_m": 4, "max_adjustment_magnitude": 1} {
		if got := field(r.Body, "data", key); got != want {
			t.Fatalf("[VOT-01] preview %s = %v, want %v: %s", key, got, want, r.Raw)
		}
	}
	byM, _ := field(r.Body, "data", "recommended_adjustment_by_m").(map[string]any)
	if len(byM) != 2 || byM["3"] != float64(1) || byM["4"] != float64(1) {
		t.Fatalf("[VOT-01] preview recommended n for each m: %s", r.Raw)
	}
	for key, want := range map[string]any{
		"quality_good_threshold": 0.7, "quality_bad_threshold": 0.45, "adjustment_magnitude": float64(1),
		"non_evaluator_sanction": "exclusion", "non_evaluator_penalty": float64(10),
	} {
		if got := field(r.Body, "data", "defaults", key); got != want {
			t.Fatalf("[VOT-01] preview default %s = %v, want %v: %s", key, got, want, r.Raw)
		}
	}

	open := func(config map[string]any) response {
		return do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
			"stage": "voting", "estimated_end_date": date(14), "voting_config": config,
		})
	}

	// [VOT-E5] n above its cap, and m below min(3, k − 1), are refused; nothing is written.
	for what, config := range map[string]map[string]any{
		"n above its cap": {"attachments_per_evaluator": 4, "adjustment_magnitude": 2},
		"m below 3":       {"attachments_per_evaluator": 2},
	} {
		r = open(config)
		expect(t, r, http.StatusBadRequest, "[VOT-E5] open the voting with "+what)
		if code := str(r.Body, "code"); code != "MATH_CONSTRAINT_VIOLATION" {
			t.Fatalf("[VOT-E5] %s: want MATH_CONSTRAINT_VIOLATION, got %s", what, r.Raw)
		}
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+eventID, author.Token, nil)
	if stage := str(r.Body, "data", "stage"); stage != "participation" {
		t.Fatalf("[VOT-E5] a refused opening left the event in %q", stage)
	}

	// [VOT-04] m = 3, below the recommended 4, is accepted; [VOT-02] the configuration takes the
	// default thresholds, the recommended n and max(10, 2n).
	r = open(map[string]any{"attachments_per_evaluator": 3})
	expect(t, r, http.StatusOK, "[VOT-04] open the voting with m below the recommended one")
	for key, want := range map[string]any{
		"attachments_per_evaluator": float64(3), "quality_good_threshold": 0.7, "quality_bad_threshold": 0.45,
		"adjustment_magnitude": float64(1), "non_evaluator_penalty": float64(10),
	} {
		if got := field(r.Body, "voting", "configuration", key); got != want {
			t.Fatalf("[VOT-02] opened configuration %s = %v, want %v: %s", key, got, want, r.Raw)
		}
	}
	if got := field(r.Body, "voting", "assignments_count"); got != float64(5) {
		t.Fatalf("[VOT-04] want 5 assignments, got %v: %s", got, r.Raw)
	}

	r = do(t, http.MethodGet, "/api/v1/events/"+eventID+"/voting-config", author.Token, nil)
	expect(t, r, http.StatusOK, "applied configuration")
	if got := field(r.Body, "data", "recommended_adjustment_magnitude"); got != float64(1) {
		t.Fatalf("applied configuration: recommended n %v, want 1: %s", got, r.Raw)
	}
}
