package handlers

import (
	"net/http"
	"testing"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// CreateEvent (#782)
// ---------------------------------------------------------------------------

func TestCreateEvent_Category(t *testing.T) {
	tests := []struct {
		name  string
		extra map[string]interface{}
		want  string
	}{
		{"[EVE-01] a category of the list", map[string]interface{}{"category": "science"}, "science"},
		{"[EVE-01] the last category of the list", map[string]interface{}{"category": "other"}, "other"},
		{"[EVE-01] no category is other", nil, "other"},
		{"[EVE-01] an empty category is other", map[string]interface{}{"category": ""}, "other"},
		{"[EVE-01] a null category is other", map[string]interface{}{"category": nil}, "other"},
		{"[EVE-01] the category does not change the cover color", map[string]interface{}{"category": "health", "cover_color": "mint"}, "health"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestEventHandlerSet()
			author := participant.NewParticipant("Ana", "Author", "author@example.com")
			s.userRepo.addUser(author)

			w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), createEventBody(tt.extra))

			require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			created := jsonBody(t, w)["event"].(map[string]interface{})
			assert.Equal(t, tt.want, created["category"])
			require.Len(t, s.eventRepo.events, 1)
			for _, stored := range s.eventRepo.events {
				assert.Equal(t, event.Category(tt.want), stored.Category)
				if color, ok := tt.extra["cover_color"]; ok {
					assert.Equal(t, event.CoverColor(color.(string)), stored.CoverColor)
				}
			}
		})
	}
}

func TestCreateEvent_RejectsCategoryOutsideTheList(t *testing.T) {
	for _, category := range []string{"sports", "Science", " science", "art"} {
		t.Run("[EVE-E29] "+category, func(t *testing.T) {
			s := newTestEventHandlerSet()
			author := participant.NewParticipant("Ana", "Author", "author@example.com")
			s.userRepo.addUser(author)

			w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(),
				createEventBody(map[string]interface{}{"category": category}))

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			assert.Equal(t, "INVALID_CATEGORY", resp["code"])
			assert.Contains(t, resp["details"], "science")
			assert.Contains(t, resp["details"], "other")
			assert.Empty(t, s.eventRepo.events, "nothing is created")
		})
	}
}

// ---------------------------------------------------------------------------
// UpdateEvent (#782)
// ---------------------------------------------------------------------------

func TestUpdateEvent_CategoryInCreationAndParticipation(t *testing.T) {
	for _, stage := range []event.Stage{event.StageCreation, event.StageParticipation} {
		t.Run("[EVE-05] "+stage.String(), func(t *testing.T) {
			f := newUpdateFixture(stage, 0)

			w := f.patch(t, map[string]interface{}{"category": "education"})

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			data := jsonBody(t, w)["data"].(map[string]interface{})
			assert.Equal(t, "education", data["category"])
			assert.Equal(t, event.CategoryEducation, f.evt.Category)
			assert.Equal(t, event.DefaultCoverColor, f.evt.CoverColor, "the cover color does not change")
		})
	}
}

func TestUpdateEvent_CategoryOnPausedOrCancelledEventsInParticipation(t *testing.T) {
	for name, set := range map[string]func(e *event.Event){
		"paused":    func(e *event.Event) { e.IsPaused = true },
		"cancelled": func(e *event.Event) { e.IsCancelled = true },
	} {
		t.Run("[EVE-05] "+name, func(t *testing.T) {
			f := newUpdateFixture(event.StageParticipation, 0)
			set(f.evt)

			w := f.patch(t, map[string]interface{}{"category": "arts"})

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			assert.Equal(t, event.CategoryArts, f.evt.Category)
		})
	}
}

func TestUpdateEvent_CategoryBlockedOutsideCreationAndParticipation(t *testing.T) {
	for _, stage := range []event.Stage{event.StageVoting, event.StageResult} {
		t.Run("[EVE-E9] "+stage.String(), func(t *testing.T) {
			f := newUpdateFixture(stage, 0)

			w := f.patch(t, map[string]interface{}{"category": "science"})

			require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			assert.Equal(t, "INVALID_UPDATE_STAGE", resp["code"])
			assert.Equal(t, stage.String(), resp["current_stage"])
			assert.Empty(t, f.s.eventRepo.updated)
			assert.Equal(t, event.CategoryOther, f.evt.Category)
		})
	}
	t.Run("[EVE-E9] with the cover color, neither changes", func(t *testing.T) {
		f := newUpdateFixture(event.StageVoting, 0)

		w := f.patch(t, map[string]interface{}{"category": "science", "cover_color": "sky"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, event.CategoryOther, f.evt.Category)
		assert.Equal(t, event.DefaultCoverColor, f.evt.CoverColor)
	})
}

func TestUpdateEvent_RejectsCategoryOutsideTheList(t *testing.T) {
	tests := []struct {
		name  string
		stage event.Stage
		body  map[string]interface{}
	}{
		{"unknown", event.StageParticipation, map[string]interface{}{"category": "sports"}},
		{"empty string", event.StageParticipation, map[string]interface{}{"category": ""}},
		{"valid name next to a bad category", event.StageCreation, map[string]interface{}{"name": "Nombre válido", "category": "sports"}},
		{"in voting it is a 400, not a 409", event.StageVoting, map[string]interface{}{"category": "sports"}},
	}
	for _, tt := range tests {
		t.Run("[EVE-E29] "+tt.name, func(t *testing.T) {
			f := newUpdateFixture(tt.stage, 0)

			w := f.patch(t, tt.body)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Equal(t, "INVALID_CATEGORY", jsonBody(t, w)["code"])
			assert.Empty(t, f.s.eventRepo.updated)
			assert.Equal(t, event.CategoryOther, f.evt.Category)
		})
	}
}

// ---------------------------------------------------------------------------
// GetAllEvents (#782)
// ---------------------------------------------------------------------------

func TestGetAllEvents_FiltersByCategory(t *testing.T) {
	s := newTestEventHandlerSet()
	sci1 := seedEvent(s, "Ciencia abierta", "org", event.StageParticipation)
	sci1.Category = event.CategoryScience
	sci2 := seedEvent(s, "Ciencia en votación", "org", event.StageVoting)
	sci2.Category = event.CategoryScience
	tech := seedEvent(s, "Tecnología abierta", "org", event.StageParticipation)
	tech.Category = event.CategoryTechnology
	seedEvent(s, "Sin categoría", "org", event.StageResult)

	t.Run("[EXP-01] only the events of the category, each with its category", func(t *testing.T) {
		w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "category=science&limit=100", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		names := map[string]interface{}{}
		for _, item := range resp["data"].([]interface{}) {
			m := item.(map[string]interface{})
			names[m["name"].(string)] = m["category"]
		}
		assert.Equal(t, map[string]interface{}{"Ciencia abierta": "science", "Ciencia en votación": "science"}, names)
		assert.Equal(t, float64(2), resp["pagination"].(map[string]interface{})["total"])
	})

	t.Run("[EXP-01] the stage counts follow the category and the search", func(t *testing.T) {
		w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "category=science&stage=voting", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Len(t, resp["data"], 1)
		assert.Equal(t, map[string]interface{}{"participation": float64(1), "voting": float64(1), "results": float64(0)}, resp["stage_counts"])

		w = performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "category=science&q=votaci", nil)
		resp = jsonBody(t, w)
		assert.Equal(t, map[string]interface{}{"participation": float64(0), "voting": float64(1), "results": float64(0)}, resp["stage_counts"])
	})

	t.Run("[EXP-01] without the filter every category is listed", func(t *testing.T) {
		w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "limit=100", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Len(t, jsonBody(t, w)["data"], 4)
	})

	t.Run("[EXP-E6] an unknown category is refused with the valid ones", func(t *testing.T) {
		w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "category=sports", nil)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "INVALID_CATEGORY_FILTER", resp["code"])
		assert.Len(t, resp["valid_categories"], 10)
	})
}

func TestGetAllEvents_ExposesTheOrganizer(t *testing.T) {
	s := newTestEventHandlerSet()
	seedEvent(s, "Con organizador", "Club de Astronomía", event.StageParticipation)

	w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	item := jsonBody(t, w)["data"].([]interface{})[0].(map[string]interface{})
	assert.Equal(t, "Club de Astronomía", item["organizer"])
	assert.Equal(t, "other", item["category"])
}

func TestGetUserEvents_ScopeAllExposesCategory(t *testing.T) {
	f := newScopeFixture()
	f.o2.Category = event.CategoryScience

	code, body := f.get(t, "all", f.user.ID, participant.RoleParticipant)
	require.Equal(t, http.StatusOK, code)

	byName := userEventsByName(t, body)
	assert.Equal(t, "science", byName["O2"]["category"])
	assert.Equal(t, "other", byName["P1"]["category"])
}
