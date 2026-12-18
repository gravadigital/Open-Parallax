//go:build e2e

package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
)

// The capacity of an event against simultaneous registrations and the author lowering it (#752):
// it is never exceeded nor left below the registered participants.
func TestCapacityAgainstSimultaneousRegistrations(t *testing.T) {
	t.Run("[GAR-12][INV-10][INS-E6][EVE-E10] six simultaneous registrations in an event with a capacity of two register exactly two, the others are answered 400 MAX_PARTICIPANTS_REACHED, and the capacity cannot go below them", testSimultaneousRegistrationsAgainstTheCapacity)
}

func testSimultaneousRegistrationsAgainstTheCapacity(t *testing.T) {
	const capacity, registrations = 2, 6
	organizer := participantSignUp(t, "Organizadora")
	eventID := createEvent(t, organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID, organizer.Token, map[string]any{"max_participants": capacity})
	expect(t, r, http.StatusOK, "set the capacity")
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")

	participants := make([]user, registrations)
	requests := make([]*http.Request, registrations)
	for i := range participants {
		participants[i] = participantSignUp(t, "Inscrita")
		req, err := http.NewRequest(http.MethodPost, apiURL+"/api/v1/events/"+eventID+"/register", nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+participants[i].Token)
		req.Header.Set("X-Forwarded-For", clientOf(t))
		requests[i] = req
	}

	type answer struct {
		status int
		body   map[string]any
		raw    string
		err    error
	}
	answers := make([]answer, registrations)
	var start, done sync.WaitGroup
	start.Add(1)
	for i, req := range requests {
		done.Add(1)
		go func(i int, req *http.Request) {
			defer done.Done()
			start.Wait()
			res, err := httpClient.Do(req)
			if err != nil {
				answers[i] = answer{err: err}
				return
			}
			defer res.Body.Close()
			raw, _ := io.ReadAll(res.Body)
			a := answer{status: res.StatusCode, raw: string(raw)}
			_ = json.Unmarshal(raw, &a.body)
			answers[i] = a
		}(i, req)
	}
	start.Done()
	done.Wait()

	created := 0
	for i, a := range answers {
		switch {
		case a.err != nil:
			t.Fatalf("registration %d: %v", i, a.err)
		case a.status == http.StatusCreated:
			created++
		case a.status == http.StatusBadRequest && str(a.body, "code") == "MAX_PARTICIPANTS_REACHED":
			if field(a.body, "max_participants") != float64(capacity) || field(a.body, "current_count") != float64(capacity) {
				t.Fatalf("registration %d: want the count and the capacity at %d, got %s", i, capacity, a.raw)
			}
		default:
			t.Fatalf("registration %d: want 201 or 400 MAX_PARTICIPANTS_REACHED, got %d %s", i, a.status, a.raw)
		}
	}
	if created != capacity {
		t.Fatalf("%d registrations were saved for a capacity of %d", created, capacity)
	}
	if ids := participantIDs(t, eventID, organizer); len(ids) != capacity {
		t.Fatalf("the event lists %d participants for a capacity of %d: %v", len(ids), capacity, ids)
	}

	// EVE-E10: the capacity does not go below the participants registered.
	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID, organizer.Token, map[string]any{"max_participants": capacity - 1})
	expect(t, r, http.StatusBadRequest, "lower the capacity below the registered")
	if str(r.Body, "code") != "MAX_PARTICIPANTS_BELOW_REGISTERED" || field(r.Body, "current_count") != float64(capacity) {
		t.Fatalf("want MAX_PARTICIPANTS_BELOW_REGISTERED with current_count %d, got %s", capacity, r.Raw)
	}
}
