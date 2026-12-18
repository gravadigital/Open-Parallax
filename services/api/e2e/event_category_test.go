//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"testing"
)

// The category of an event (#782): chosen when it is created, edited in creation and
// participation, filtered in the public list and returned by every read of the event.
func TestEventCategory(t *testing.T) {
	t.Run("[EVE-01][EVE-E29] the event is created with its category, «other» without one, and an unknown one is refused", testCreateWithCategory)
	t.Run("[EVE-05][EVE-E9][EVE-E29] the author changes the category in participation, not in voting, and an unknown one is refused", testEditCategory)
	t.Run("[EXP-01][EXP-E6] the public list filters by category, counts the stages of that category and refuses an unknown one", testListByCategory)
	t.Run("[EXP-04] my events carry the category and the organizer of each event", testMyEventsCarryCategory)
}

func createEventWith(t *testing.T, organizer user, extra map[string]any) (string, response) {
	t.Helper()
	body := map[string]any{
		"name":        unique("Evento con categoría e2e"),
		"description": "Evento creado por los tests end to end.",
		"start_date":  date(1),
		"end_date":    date(2),
	}
	for k, v := range extra {
		body[k] = v
	}
	r := do(t, http.MethodPost, "/api/v1/events", organizer.Token, body)
	return str(r.Body, "event", "id"), r
}

func testCreateWithCategory(t *testing.T) {
	author := signUp(t, "Organizadora")

	id, r := createEventWith(t, author, map[string]any{"category": "science", "cover_color": "mint"})
	expect(t, r, http.StatusCreated, "create with a category")
	if got := eventData(t, id, author); got["category"] != "science" || got["cover_color"] != "mint" {
		t.Fatalf("category and cover color after creating: %v", got)
	}

	id, r = createEventWith(t, author, nil)
	expect(t, r, http.StatusCreated, "create without a category")
	if got := eventData(t, id, author)["category"]; got != "other" {
		t.Fatalf("category without one = %v, want other", got)
	}

	_, r = createEventWith(t, author, map[string]any{"category": "sports"})
	expect(t, r, http.StatusBadRequest, "create with an unknown category")
	if str(r.Body, "code") != "INVALID_CATEGORY" {
		t.Fatalf("want INVALID_CATEGORY, got %s", r.Raw)
	}
}

func testEditCategory(t *testing.T) {
	author := signUp(t, "Organizadora")
	eventID := createEvent(t, author)
	openRegistrationOf(t, eventID, author)

	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID, author.Token, map[string]any{"category": "health"})
	expect(t, r, http.StatusOK, "edit the category in participation")
	if got := eventData(t, eventID, author)["category"]; got != "health" {
		t.Fatalf("category after the edit = %v, want health", got)
	}

	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID, author.Token, map[string]any{"category": "sports"})
	expect(t, r, http.StatusBadRequest, "edit with an unknown category")
	if str(r.Body, "code") != "INVALID_CATEGORY" {
		t.Fatalf("want INVALID_CATEGORY, got %s", r.Raw)
	}

	voting, _ := eventInVoting(t, author)
	r = do(t, http.MethodPatch, "/api/v1/events/"+voting, author.Token, map[string]any{"category": "science"})
	expect(t, r, http.StatusConflict, "edit the category in voting")
	if str(r.Body, "code") != "INVALID_UPDATE_STAGE" {
		t.Fatalf("want INVALID_UPDATE_STAGE, got %s", r.Raw)
	}
	if got := eventData(t, voting, author)["category"]; got != "other" {
		t.Fatalf("category in voting = %v, want other", got)
	}
}

func testListByCategory(t *testing.T) {
	author := signUp(t, "Organizadora")
	// A search that only matches this test's events keeps other tests' events out of the counts.
	tag := unique("Categorías")
	create := func(category string) string {
		id, r := createEventWith(t, author, map[string]any{"name": unique(tag + " " + category), "category": category, "organizer": tag})
		expect(t, r, http.StatusCreated, "create "+category)
		openRegistrationOf(t, id, author)
		return id
	}
	sci := create("science")
	create("technology")

	q := url.Values{"q": {tag}, "category": {"science"}}
	r := do(t, http.MethodGet, "/api/v1/events?"+q.Encode(), "", nil)
	expect(t, r, http.StatusOK, "list by category")
	items, _ := r.Body["data"].([]any)
	if len(items) != 1 || str(items[0], "id") != sci || str(items[0], "category") != "science" || str(items[0], "organizer") != tag {
		t.Fatalf("list by category: %s", r.Raw)
	}
	if field(r.Body, "stage_counts", "participation") != float64(1) {
		t.Fatalf("stage counts of the category: %s", r.Raw)
	}

	r = do(t, http.MethodGet, "/api/v1/events?category=sports", "", nil)
	expect(t, r, http.StatusBadRequest, "list by an unknown category")
	if str(r.Body, "code") != "INVALID_CATEGORY_FILTER" {
		t.Fatalf("want INVALID_CATEGORY_FILTER, got %s", r.Raw)
	}
}

func testMyEventsCarryCategory(t *testing.T) {
	author := signUp(t, "Organizadora")
	id, r := createEventWith(t, author, map[string]any{"category": "education"})
	expect(t, r, http.StatusCreated, "create")

	r = do(t, http.MethodGet, "/api/v1/users/"+author.ID+"/events?scope=all", author.Token, nil)
	expect(t, r, http.StatusOK, "my events")
	items, _ := r.Body["data"].([]any)
	for _, item := range items {
		if str(item, "id") == id {
			if str(item, "category") != "education" || str(item, "organizer") == "" {
				t.Fatalf("my event without category or organizer: %v", item)
			}
			return
		}
	}
	t.Fatalf("the event is not in my events: %s", r.Raw)
}
