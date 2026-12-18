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
	t.Run("[VOT-01][VOT-02][VOT-04][VOT-E3][VOT-E5][VOT-11] the author sees the bounds and the quality levels, an m below the recommended one opens the voting with the defaults (the balanced level), and n above its cap, a level that is not one of the three or a request with thresholds are refused", testVotingCalibration)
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
		"quality_level": "balanced", "adjustment_magnitude": float64(1),
		"non_evaluator_sanction": "exclusion", "non_evaluator_penalty": float64(10),
	} {
		if got := field(r.Body, "data", "defaults", key); got != want {
			t.Fatalf("[VOT-01] preview default %s = %v, want %v: %s", key, got, want, r.Raw)
		}
	}
	if got := fmt.Sprint(field(r.Body, "data", "quality_levels")); got != "[flexible balanced strict]" {
		t.Fatalf("[VOT-01] preview quality levels %s: %s", got, r.Raw)
	}
	if field(r.Body, "data", "defaults", "quality_good_threshold") != nil {
		t.Fatalf("[VOT-01] the preview no longer reports thresholds: %s", r.Raw)
	}

	open := func(config map[string]any) response {
		return do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", author.Token, map[string]any{
			"stage": "voting", "estimated_end_date": date(14), "voting_config": config,
		})
	}

	// [VOT-E5] n above its cap, and m below min(3, k − 1), are refused; [VOT-E3] so are a level
	// that is not one of the three and a request with thresholds. Nothing is written.
	for what, refusal := range map[string]struct {
		config map[string]any
		code   string
	}{
		"n above its cap":          {map[string]any{"attachments_per_evaluator": 4, "adjustment_magnitude": 2}, "MATH_CONSTRAINT_VIOLATION"},
		"m below 3":                {map[string]any{"attachments_per_evaluator": 2}, "MATH_CONSTRAINT_VIOLATION"},
		"an unknown level":         {map[string]any{"attachments_per_evaluator": 4, "quality_level": "extreme"}, "INVALID_THRESHOLDS"},
		"quality thresholds":       {map[string]any{"attachments_per_evaluator": 4, "quality_good_threshold": 0.7, "quality_bad_threshold": 0.45}, "INVALID_THRESHOLDS"},
		"a level with a threshold": {map[string]any{"attachments_per_evaluator": 4, "quality_level": "strict", "quality_good_threshold": 0.8}, "INVALID_THRESHOLDS"},
		"a null threshold":         {map[string]any{"attachments_per_evaluator": 4, "quality_good_threshold": nil}, "INVALID_THRESHOLDS"},
	} {
		r = open(refusal.config)
		expect(t, r, http.StatusBadRequest, "open the voting with "+what)
		if code := str(r.Body, "code"); code != refusal.code {
			t.Fatalf("%s: want %s, got %s", what, refusal.code, r.Raw)
		}
	}
	r = do(t, http.MethodGet, "/api/v1/events/"+eventID, author.Token, nil)
	if stage := str(r.Body, "data", "stage"); stage != "participation" {
		t.Fatalf("[VOT-E5] a refused opening left the event in %q", stage)
	}

	// [VOT-04] m = 3, below the recommended 4, is accepted; [VOT-02] the configuration takes the
	// balanced level with its thresholds, the recommended n and max(10, 2n).
	r = open(map[string]any{"attachments_per_evaluator": 3})
	expect(t, r, http.StatusOK, "[VOT-04] open the voting with m below the recommended one")
	for key, want := range map[string]any{
		"attachments_per_evaluator": float64(3), "quality_level": "balanced", "quality_good_threshold": 0.7, "quality_bad_threshold": 0.45,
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
	if got := field(r.Body, "data", "quality_level"); got != "balanced" {
		t.Fatalf("[VOT-11] applied configuration: level %v, want balanced: %s", got, r.Raw)
	}
}
