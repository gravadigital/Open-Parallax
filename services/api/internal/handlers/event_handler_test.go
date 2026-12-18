package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/notification"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/email"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testEventHandlerSet bundles the mock repositories an EventHandler needs.
type testEventHandlerSet struct {
	eventRepo      *mockEventRepository
	userRepo       *mockUserRepository
	attachmentRepo *mockAttachmentRepository
	voteRepo       *mockVoteRepository
	setupRepo      *mockVotingSetupRepository
	notifRepo      *mockNotificationRepository
	handler        *EventHandler
}

func newTestEventHandlerSet() *testEventHandlerSet {
	s := &testEventHandlerSet{
		eventRepo:      newMockEventRepository(),
		userRepo:       newMockUserRepository(),
		attachmentRepo: newMockAttachmentRepository(),
		voteRepo:       newMockVoteRepository(),
		notifRepo:      newMockNotificationRepository(),
	}
	s.setupRepo = &mockVotingSetupRepository{eventRepo: s.eventRepo}
	// Email disabled by default config, so goroutine-fired notifications are
	// no-ops and won't panic or block on a real SMTP connection.
	s.handler = NewEventHandler(s.eventRepo, s.userRepo, s.attachmentRepo, s.voteRepo, s.setupRepo, email.NewEmailService(&config.Config{}), nil, &config.Config{}, notification.NewService(s.notifRepo))
	return s
}

// useVoteHandler makes vh the handler that calculates the results, and its repositories the ones
// the emulated publication transaction hands to the calculation.
func useVoteHandler(s *testEventHandlerSet, vh *DistributedVoteHandler) {
	s.handler.voteHandler = vh
	s.setupRepo.repos = vh.repositories()
}

func dateStr(t time.Time) string {
	return t.Format("2006-01-02")
}

// setEventParticipantCount seeds n participants for an event so stage-advance
// validation tests can exercise the minimum-participants rule without
// building full registration flows.
func setEventParticipantCount(s *testEventHandlerSet, eventID string, n int) {
	roles := make([]*participant.UserWithEventRole, 0, n)
	for i := 0; i < n; i++ {
		u := participant.NewParticipant("P", "articipant", uuid.NewString()+"@example.com")
		s.userRepo.addUser(u)
		roles = append(roles, &participant.UserWithEventRole{User: *u, EventRole: "participant"})
	}
	s.userRepo.setEventParticipants(eventID, roles)
}

// performAuthedRequest is like performRequest but also injects a "user_id"
// into the Gin context, mimicking the JWT auth middleware.
func performAuthedRequest(t *testing.T, method string, handlerFunc gin.HandlerFunc, params gin.Params, userID string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	var bodyReader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(b)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req := httptest.NewRequest(method, "/test", bodyReader)
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Params = params
	if userID != "" {
		c.Set("user_id", userID)
	}

	handlerFunc(c)
	return w
}

// ---------------------------------------------------------------------------
// CreateEvent
// ---------------------------------------------------------------------------

func TestCreateEvent_Success(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 6)),
		"organizer":   "Astro Club",
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "EVENT_CREATED", resp["code"])
}

func TestCreateEvent_RejectsUnauthenticated(t *testing.T) {
	s := newTestEventHandlerSet()
	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 6)),
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, "", body)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestCreateEvent_RejectsPastStartDate(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, -1)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 1)),
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "PAST_START_DATE", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsEndBeforeStart(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 1)),
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_DATE_RANGE", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsDurationTooShort(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	sameDay := dateStr(time.Now().AddDate(0, 0, 3))
	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  sameDay,
		"end_date":    sameDay,
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "DURATION_TOO_SHORT", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsDurationTooLong(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 1)),
		"end_date":    dateStr(time.Now().AddDate(2, 0, 0)),
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "DURATION_TOO_LONG", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsDuplicateName(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)
	existing := event.NewEvent("Star Party", "desc", author.ID, time.Now(), time.Now().AddDate(0, 0, 1), "org")
	s.eventRepo.addEvent(existing)

	body := map[string]interface{}{
		"name":        "Star Party",
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 6)),
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "DUPLICATE_EVENT_NAME", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsMaxParticipantsBelowOne(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":             "Star Party",
		"description":      "An evening of stargazing.",
		"start_date":       dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":         dateStr(time.Now().AddDate(0, 0, 6)),
		"max_participants": 0,
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_MAX_PARTICIPANTS", jsonBody(t, w)["code"])
}

func TestCreateEvent_RejectsMaxParticipantsAboveLimit(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":             "Star Party",
		"description":      "An evening of stargazing.",
		"start_date":       dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":         dateStr(time.Now().AddDate(0, 0, 6)),
		"max_participants": 101,
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "MAX_PARTICIPANTS_LIMIT_EXCEEDED", jsonBody(t, w)["code"])
}

func TestCreateEvent_AcceptsValidMaxParticipants(t *testing.T) {
	s := newTestEventHandlerSet()
	author := participant.NewParticipant("Ana", "Author", "author@example.com")
	s.userRepo.addUser(author)

	body := map[string]interface{}{
		"name":             "Star Party",
		"description":      "An evening of stargazing.",
		"start_date":       dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":         dateStr(time.Now().AddDate(0, 0, 6)),
		"max_participants": 50,
	}
	w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	data := jsonBody(t, w)["event"].(map[string]interface{})
	assert.Equal(t, float64(50), data["max_participants"])
}

// ---------------------------------------------------------------------------
// UpdateEventStage — the stage machine gate for voting eligibility
// ---------------------------------------------------------------------------

func TestUpdateEventStage_RejectsInvalidTransition(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{"stage": "voting"} // creation -> voting is not allowed directly
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEventStage,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_TRANSITION", jsonBody(t, w)["code"])
}

func TestUpdateEventStage_RequiresEstimatedDateForParticipation(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{"stage": "participation"}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEventStage,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "MISSING_ESTIMATED_DATE", jsonBody(t, w)["code"])
}

// openVotingFixture seeds an event in participation with `inscribed`
// participants, of whom the first `proposals` uploaded a proposal.
type openVotingFixture struct {
	event       *event.Event
	users       []*participant.User
	attachments []*attachment.Attachment
}

func seedOpenVoting(s *testEventHandlerSet, inscribed, proposals int) openVotingFixture {
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageParticipation
	s.eventRepo.addEvent(e)

	f := openVotingFixture{event: e}
	roles := make([]*participant.UserWithEventRole, inscribed)
	for i := 0; i < inscribed; i++ {
		u := participant.NewParticipant("P", "articipant", uuid.NewString()+"@example.com")
		s.userRepo.addUser(u)
		f.users = append(f.users, u)
		roles[i] = &participant.UserWithEventRole{User: *u, EventRole: "participant"}
		if i < proposals {
			a := attachmentFor(e.ID, u.ID)
			s.attachmentRepo.addAttachment(a)
			f.attachments = append(f.attachments, a)
		}
	}
	s.userRepo.setEventParticipants(e.ID.String(), roles)
	return f
}

func patchStage(t *testing.T, s *testEventHandlerSet, eventID uuid.UUID, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	return performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEventStage,
		gin.Params{{Key: "event_id", Value: eventID.String()}}, "", body)
}

func votingBody(date string, cfg map[string]interface{}) map[string]interface{} {
	body := map[string]interface{}{"stage": "voting", "estimated_end_date": date}
	if cfg != nil {
		body["voting_config"] = cfg
	}
	return body
}

func TestUpdateEventStage_OpensVotingInOneOperation(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 4, 3)
	date := dateStr(time.Now().AddDate(0, 0, 3))

	w := patchStage(t, s, f.event.ID, votingBody(date, map[string]interface{}{"attachments_per_evaluator": 2}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "STAGE_UPDATED", resp["code"])
	assert.Equal(t, map[string]interface{}{"from": "participation", "to": "voting"}, resp["transition"])
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, "voting", data["stage"])
	assert.Equal(t, date, data["voting_estimated_end_date"])

	voting := resp["voting"].(map[string]interface{})
	assert.Equal(t, float64(3), voting["assignments_count"])
	assert.Equal(t, float64(3), voting["total_attachments"])
	cfg := voting["configuration"].(map[string]interface{})
	assert.Equal(t, float64(2), cfg["attachments_per_evaluator"])
	assert.Equal(t, "balanced", cfg["quality_level"], "[VOT-02] without a level the configuration is balanced")
	assert.Equal(t, 0.7, cfg["quality_good_threshold"], "[VOT-02]")
	assert.Equal(t, 0.45, cfg["quality_bad_threshold"], "[VOT-02]")
	assert.Equal(t, float64(1), cfg["adjustment_magnitude"], "[VOT-02]")
	assert.Equal(t, float64(10), cfg["non_evaluator_penalty"], "[VOT-02]")
	assert.Equal(t, float64(2), cfg["min_evaluations_per_file"])
	assert.Equal(t, f.event.ID.String(), cfg["event_id"])
	assert.NotEmpty(t, cfg["id"])
	assert.NotEqual(t, "0001-01-01T00:00:00Z", cfg["created_at"])
	assert.NotEqual(t, "0001-01-01T00:00:00Z", cfg["updated_at"])
	assert.Equal(t, 1, s.setupRepo.calls)
	assert.Zero(t, s.eventRepo.stageUpdates, "the stage is written inside OpenVoting")
}

func TestUpdateEventStage_OnlyParticipantsWithProposalEvaluate(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 4, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 2}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	require.Len(t, s.setupRepo.assignments, 3)
	owners := map[uuid.UUID]uuid.UUID{} // attachment -> owner
	for _, a := range f.attachments {
		owners[a.ID] = a.ParticipantID
	}
	for _, a := range s.setupRepo.assignments {
		assert.NotEqual(t, f.users[3].ID, a.ParticipantID, "participant without proposal must not evaluate")
		assert.Len(t, a.AttachmentIDs, 2)
		for _, id := range a.GetAttachmentUUIDs() {
			assert.NotEqual(t, a.ParticipantID, owners[id], "own proposal assigned")
		}
	}
}

func TestUpdateEventStage_RejectsVotingWithFewerThanThreeProposals(t *testing.T) {
	for _, proposals := range []int{2, 0} {
		s := newTestEventHandlerSet()
		f := seedOpenVoting(s, 5, proposals)

		w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 2}))

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "INSUFFICIENT_ATTACHMENTS", resp["code"])
		assert.Equal(t, float64(proposals), resp["current_count"])
		assert.Equal(t, float64(3), resp["required_minimum"])
		assert.Zero(t, s.setupRepo.calls)
	}
}

func TestUpdateEventStage_ThreeInscribedIsNoLongerTheRule(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 10, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 2}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	voting := jsonBody(t, w)["voting"].(map[string]interface{})
	assert.Equal(t, float64(3), voting["assignments_count"])
	assert.Equal(t, float64(3), voting["total_attachments"])
}

func TestUpdateEventStage_TheLevelTakesTheThresholdsOfTheDeploy(t *testing.T) {
	t.Run("[VOT-02][779-AC-02] opening with a level stores the thresholds the deploy has for it", func(t *testing.T) {
		s := newTestEventHandlerSet()
		s.handler.config.Quality.Levels = vote.DefaultQualityLevels()
		s.handler.config.Quality.Levels.Strict = vote.QualityThresholds{Good: 0.9, Bad: 0.5}
		f := seedOpenVoting(s, 4, 3)

		w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)),
			map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "strict"}))

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		saved := s.setupRepo.config
		require.NotNil(t, saved)
		require.NotNil(t, saved.QualityLevel)
		assert.Equal(t, vote.QualityStrict, *saved.QualityLevel)
		assert.Equal(t, 0.9, saved.QualityGoodThreshold)
		assert.Equal(t, 0.5, saved.QualityBadThreshold)
	})
}

func TestUpdateEventStage_RejectsVotingWithoutConfiguration(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 3, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), nil))

	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "MISSING_VOTING_CONFIG", jsonBody(t, w)["code"])
	assert.Zero(t, s.setupRepo.calls)
}

func TestUpdateEventStage_VotingConfigurationDefaultsAndRules(t *testing.T) {
	tests := []struct {
		name       string
		inscribed  int
		cfg        map[string]interface{}
		wantStatus int
		wantCode   string
		check      func(t *testing.T, cfg map[string]interface{}, assignments float64)
	}{
		{
			name: "default min evaluations is min(3, m) with k=4", inscribed: 4,
			cfg: map[string]interface{}{"attachments_per_evaluator": 3}, wantStatus: http.StatusOK,
			check: func(t *testing.T, cfg map[string]interface{}, assignments float64) {
				assert.Equal(t, float64(3), cfg["min_evaluations_per_file"])
				assert.Equal(t, float64(4), assignments)
			},
		},
		{
			name: "coverage not reachable", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 3},
			wantStatus: http.StatusBadRequest, wantCode: "MATH_CONSTRAINT_VIOLATION",
		},
		{
			name: "m above k-1", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 3}, wantStatus: http.StatusBadRequest, wantCode: "M_EXCEEDS_EVALUABLE",
		},
		{
			name: "m below the minimum", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 1}, wantStatus: http.StatusBadRequest, wantCode: "MATH_CONSTRAINT_VIOLATION",
		},
		{
			name: "[VOT-02] the strict level stores its thresholds", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "strict"},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, cfg map[string]interface{}, _ float64) {
				assert.Equal(t, "strict", cfg["quality_level"])
				assert.Equal(t, 0.8, cfg["quality_good_threshold"])
				assert.Equal(t, 0.55, cfg["quality_bad_threshold"])
			},
		},
		{
			name: "[VOT-02] the flexible level stores its thresholds", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "flexible"},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, cfg map[string]interface{}, _ float64) {
				assert.Equal(t, "flexible", cfg["quality_level"])
				assert.Equal(t, 0.6, cfg["quality_good_threshold"])
				assert.Equal(t, 0.35, cfg["quality_bad_threshold"])
			},
		},
		{
			name: "[VOT-02] a null level is the balanced one", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": nil},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, cfg map[string]interface{}, _ float64) {
				assert.Equal(t, "balanced", cfg["quality_level"])
			},
		},
		{
			name: "[VOT-E3] a level that is not flexible, balanced or strict", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "extreme"},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a level that is not a string", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": 2},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a request that brings the balanced thresholds", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_good_threshold": 0.7, "quality_bad_threshold": 0.45},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a request that brings only the bad threshold, with a level", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "balanced", "quality_bad_threshold": 0.45},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a request that brings a null threshold", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_good_threshold": nil},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a request that brings a null bad threshold with a level", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "strict", "quality_bad_threshold": nil},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a threshold outside 0 to 1 is rejected as a threshold", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_good_threshold": 5},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E3] a threshold that is not a number is rejected as a threshold", inscribed: 3,
			cfg:        map[string]interface{}{"attachments_per_evaluator": 2, "quality_good_threshold": "alto"},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_THRESHOLDS",
		},
		{
			name: "[VOT-E21] n of 11", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 2, "adjustment_magnitude": 11}, wantStatus: http.StatusBadRequest, wantCode: "INVALID_PAYLOAD",
		},
		{
			name: "[VOT-E21] min evaluations of 21", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 21}, wantStatus: http.StatusBadRequest, wantCode: "INVALID_PAYLOAD",
		},
		{
			name: "m of zero", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 0}, wantStatus: http.StatusBadRequest, wantCode: "INVALID_PAYLOAD",
		},
		{
			name: "m of 51", inscribed: 3,
			cfg: map[string]interface{}{"attachments_per_evaluator": 51}, wantStatus: http.StatusBadRequest, wantCode: "INVALID_PAYLOAD",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestEventHandlerSet()
			f := seedOpenVoting(s, tt.inscribed, tt.inscribed)

			w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), tt.cfg))

			require.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, resp["code"])
				assert.Zero(t, s.setupRepo.calls)
				return
			}
			voting := resp["voting"].(map[string]interface{})
			tt.check(t, voting["configuration"].(map[string]interface{}), voting["assignments_count"].(float64))
		})
	}
}

func TestUpdateEventStage_VotingSetupFailureReturns500WithoutWritingTheStage(t *testing.T) {
	t.Run("[VOT-E20] an internal failure saving the voting answers 500 VOTING_SETUP_ERROR and the event stays in participation", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedOpenVoting(s, 4, 3)
		s.setupRepo.eventRepo = nil
		s.setupRepo.OpenVotingFunc = func(string, *time.Time, *vote.VotingConfiguration, []*vote.Assignment) error {
			return errors.New("insert assignments")
		}

		w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 2}))

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "VOTING_SETUP_ERROR", resp["code"])
		assert.NotContains(t, resp, "data")
		assert.Equal(t, event.StageParticipation, f.event.Stage)
		assert.Zero(t, s.eventRepo.stageUpdates)
	})
}

func TestUpdateEventStage_OpeningReplacesAnExistingConfiguration(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 3, 3)
	// A configuration created earlier through the deprecated endpoint is
	// replaced inside OpenVoting, so the handler must not reject it.
	date := dateStr(time.Now().AddDate(0, 0, 3))

	w := patchStage(t, s, f.event.ID, votingBody(date, map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 2}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, 2, s.setupRepo.config.MinEvaluationsPerFile)
	assert.Equal(t, f.event.ID.String(), s.setupRepo.eventID)
}

func TestUpdateEventStage_IgnoresVotingConfigOutsideVoting(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{
		"stage": "participation", "estimated_end_date": dateStr(time.Now().AddDate(0, 0, 3)),
		"voting_config": map[string]interface{}{"attachments_per_evaluator": 2},
	}
	w := patchStage(t, s, e.ID, body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.NotContains(t, jsonBody(t, w), "voting")
	assert.Zero(t, s.setupRepo.calls)
	assert.Equal(t, 1, s.eventRepo.stageUpdates)
}

func TestUpdateEventStage_OpensVotingWithExclusionByDefault(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 3, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 2}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotNil(t, s.setupRepo.config)
	assert.Equal(t, vote.SanctionExclusion, s.setupRepo.config.NonEvaluatorSanction)
	assert.Equal(t, vote.DefaultNonEvaluatorPenaltyFor(s.setupRepo.config.AdjustmentMagnitude), s.setupRepo.config.NonEvaluatorPenalty)
}

func TestUpdateEventStage_OpensVotingWithPenalty(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 3, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{
		"attachments_per_evaluator": 2, "non_evaluator_sanction": "penalty", "non_evaluator_penalty": 7,
	}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, vote.SanctionPenalty, s.setupRepo.config.NonEvaluatorSanction)
	assert.Equal(t, 7, s.setupRepo.config.NonEvaluatorPenalty)
}

func TestUpdateEventStage_RejectsInvalidSanction(t *testing.T) {
	for name, cfg := range map[string]map[string]interface{}{
		"unknown sanction": {"attachments_per_evaluator": 2, "non_evaluator_sanction": "warning"},
		"penalty of zero":  {"attachments_per_evaluator": 2, "non_evaluator_sanction": "penalty", "non_evaluator_penalty": 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestEventHandlerSet()
			f := seedOpenVoting(s, 3, 3)

			w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), cfg))

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Equal(t, "INVALID_SANCTION", jsonBody(t, w)["code"])
			assert.Zero(t, s.setupRepo.calls)
		})
	}
}

// The preview and the opening must agree on which m is acceptable.
func TestUpdateEventStage_AcceptsRecommendedMAndRejectsBelowMinimum(t *testing.T) {
	tests := []struct{ k, recommended, belowMin int }{{3, 2, 1}, {4, 3, 2}, {10, 8, 2}}
	for _, tt := range tests {
		minM, _, recommendedM := vote.VotingBounds(tt.k)
		require.Equal(t, tt.recommended, recommendedM)
		require.Equal(t, tt.belowMin, minM-1)

		s := newTestEventHandlerSet()
		f := seedOpenVoting(s, tt.k, tt.k)
		w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": recommendedM}))
		assert.Equal(t, http.StatusOK, w.Code, "k=%d recommended: %s", tt.k, w.Body.String())

		s = newTestEventHandlerSet()
		f = seedOpenVoting(s, tt.k, tt.k)
		w = patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": tt.belowMin}))
		require.Equal(t, http.StatusBadRequest, w.Code, "k=%d below min", tt.k)
		assert.Equal(t, "MATH_CONSTRAINT_VIOLATION", jsonBody(t, w)["code"])
	}
}

func TestUpdateEventStage_AcceptsMBelowTheRecommended(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 5, 5)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 3}))

	require.Equal(t, http.StatusOK, w.Code, "[VOT-04] m=3 is accepted with k=5, below the recommended 4: %s", w.Body.String())
	assert.Equal(t, 3, s.setupRepo.config.AttachmentsPerEvaluator)
	assert.NotContains(t, w.Body.String(), "warning", "[VOT-04] the api accepts it without a warning (DEC-35)")
}

func TestUpdateEventStage_DefaultAdjustmentAndPenaltyFollowKAndM(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 100, 100)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{"attachments_per_evaluator": 8}))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, 9, s.setupRepo.config.AdjustmentMagnitude, "[VOT-02] k=100, m=8 gives n=9")
	assert.Equal(t, 18, s.setupRepo.config.NonEvaluatorPenalty, "[VOT-02] max(10, 2·9)")
	assert.Equal(t, 0.7, s.setupRepo.config.QualityGoodThreshold, "[VOT-02]")
	assert.Equal(t, 0.45, s.setupRepo.config.QualityBadThreshold, "[VOT-02]")
}

func TestUpdateEventStage_RejectsAdjustmentAboveItsCap(t *testing.T) {
	s := newTestEventHandlerSet()
	f := seedOpenVoting(s, 3, 3)

	w := patchStage(t, s, f.event.ID, votingBody(dateStr(time.Now().AddDate(0, 0, 3)), map[string]interface{}{
		"attachments_per_evaluator": 2, "adjustment_magnitude": 2,
	}))

	require.Equal(t, http.StatusBadRequest, w.Code, "[VOT-E5] with 3 proposals n is at most 1")
	assert.Equal(t, "MATH_CONSTRAINT_VIOLATION", jsonBody(t, w)["code"])
	assert.Zero(t, s.setupRepo.calls)
}

func TestUpdateEventStage_RejectsPastEstimatedDate(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{"stage": "participation", "estimated_end_date": dateStr(time.Now().AddDate(0, 0, -2))}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEventStage,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_ESTIMATED_DATE", jsonBody(t, w)["code"])
}

// ---------------------------------------------------------------------------
// UpdateEstimatedEndDate — includes the disabled "no advancing deadlines"
// business rule (dead code: `if false && ...`), which we document rather
// than silently rely on.
// ---------------------------------------------------------------------------

func TestUpdateEstimatedEndDate_RejectsWrongStage(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageVoting
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{"stage": "participation", "estimated_end_date": dateStr(time.Now().AddDate(0, 0, 3))}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEstimatedEndDate,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_STAGE_FOR_EDIT", jsonBody(t, w)["code"])
}

// TestUpdateEstimatedEndDate_RejectsAdvancingDeadline is a regression test
// for a fix applied after review: the handler used to have a fully-written
// check to reject advancing a deadline earlier than it already is, but it
// was guarded behind `if false && ...` and so never actually ran - the
// organizer could silently advance a deadline for a stage already in
// progress. The guard has been removed so the restriction is enforced again:
// once a stage's estimated end date is set and hasn't passed yet, it can
// only be postponed, never brought forward.
func TestUpdateEstimatedEndDate_RejectsAdvancingDeadline(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 10), "org")
	e.Stage = event.StageParticipation
	farFuture := time.Now().AddDate(0, 0, 8)
	e.ParticipationEstimatedEndDate = &farFuture
	s.eventRepo.addEvent(e)

	// Try to move the deadline earlier than the current one.
	nearer := time.Now().AddDate(0, 0, 2)
	body := map[string]interface{}{"stage": "participation", "estimated_end_date": dateStr(nearer)}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEstimatedEndDate,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Equal(t, "CANNOT_ADVANCE_DEADLINE", jsonBody(t, w)["code"])
}

func TestUpdateEstimatedEndDate_AllowsPostponingDeadline(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 10), "org")
	e.Stage = event.StageParticipation
	current := time.Now().AddDate(0, 0, 2)
	e.ParticipationEstimatedEndDate = &current
	s.eventRepo.addEvent(e)

	// Move the deadline later than the current one.
	later := time.Now().AddDate(0, 0, 8)
	body := map[string]interface{}{"stage": "participation", "estimated_end_date": dateStr(later)}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEstimatedEndDate,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "ESTIMATED_DATE_UPDATED", jsonBody(t, w)["code"])
}

// TestUpdateEstimatedEndDate_AllowsAdvancingWhenNoCurrentDeadline covers the
// case where the stage has no estimated end date set yet - there is nothing
// to "advance", so the restriction (which only applies when currentDate !=
// nil) must not block setting an initial date.
func TestUpdateEstimatedEndDate_AllowsAdvancingWhenNoCurrentDeadline(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 10), "org")
	e.Stage = event.StageParticipation // ParticipationEstimatedEndDate left nil
	s.eventRepo.addEvent(e)

	body := map[string]interface{}{"stage": "participation", "estimated_end_date": dateStr(time.Now().AddDate(0, 0, 2))}
	w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEstimatedEndDate,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// ---------------------------------------------------------------------------
// RegisterParticipant
// ---------------------------------------------------------------------------

func newRegisterableEvent() (*event.Event, uuid.UUID) {
	authorID := uuid.New()
	e := event.NewEvent("Event", "desc", authorID, time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageParticipation
	return e, authorID
}

// verifiedParticipant adds to repo an account with its email verified.
func verifiedParticipant(repo *mockUserRepository, name, email string) *participant.User {
	u := participant.NewParticipant(name, "", email)
	verified := time.Now().Add(-time.Hour)
	u.EmailVerifiedAt = &verified
	repo.addUser(u)
	return u
}

// register sends the registration of eventID with the session of userID (no session when empty).
func register(t *testing.T, s *testEventHandlerSet, eventID uuid.UUID, userID string, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	return performAuthedRequest(t, http.MethodPost, s.handler.RegisterParticipant,
		gin.Params{{Key: "event_id", Value: eventID.String()}}, userID, body)
}

func TestRegisterParticipant(t *testing.T) {
	t.Run("[INS-01][GAR-19] the account of the session is registered: the name and email in the body are ignored and no account is created", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		ana := verifiedParticipant(s.userRepo, "Ana", "ana@example.com")
		victim := verifiedParticipant(s.userRepo, "Victima", "victim@example.com")
		accounts := len(s.userRepo.users)

		w := register(t, s, e.ID, ana.ID.String(), map[string]interface{}{
			"participant_name": "Otra", "participant_email": "victim@example.com",
		})

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]interface{})
		assert.Equal(t, ana.ID.String(), data["participant_id"])
		assert.Equal(t, "Ana", data["participant_name"])
		assert.Equal(t, "ana@example.com", data["participant_email"])
		assert.Equal(t, "PARTICIPANT_REGISTERED", jsonBody(t, w)["code"])
		assert.Equal(t, []string{ana.ID.String()}, s.eventRepo.addedParticipants(e.ID.String()), "only the session's account is registered")
		assert.NotContains(t, s.eventRepo.addedParticipants(e.ID.String()), victim.ID.String())
		assert.Len(t, s.userRepo.users, accounts, "no account is created")
	})

	t.Run("[INS-01] a body that is not even JSON is ignored too", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		ana := verifiedParticipant(s.userRepo, "Ana", "ana@example.com")

		w := register(t, s, e.ID, ana.ID.String(), "not json")
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	})

	t.Run("[INS-E21] without a session the handler is never reached by the router; called anyway it answers 401 UNAUTHORIZED and creates nothing", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)

		w := register(t, s, e.ID, "", map[string]interface{}{"participant_name": "Ana", "participant_email": "ana@example.com"})
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Equal(t, "UNAUTHORIZED", jsonBody(t, w)["error"])
		assert.Empty(t, s.userRepo.users)
		assert.Empty(t, s.eventRepo.addedParticipants(e.ID.String()))
	})

	t.Run("[INS-E21] a session whose account does not exist answers 401 UNAUTHORIZED", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)

		w := register(t, s, e.ID, uuid.NewString(), nil)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Empty(t, s.eventRepo.addedParticipants(e.ID.String()))
	})

	t.Run("[INS-E22][INV-14] an account without its email verified is not registered: 403 EMAIL_NOT_VERIFIED", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		unverified := participant.NewParticipant("Ana", "", "ana@example.com")
		s.userRepo.addUser(unverified)

		w := register(t, s, e.ID, unverified.ID.String(), nil)
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Equal(t, "EMAIL_NOT_VERIFIED", jsonBody(t, w)["code"])
		assert.Empty(t, s.eventRepo.addedParticipants(e.ID.String()))
	})

	t.Run("[INS-03] the stage is checked before reading the account", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		e.Stage = event.StageVoting
		s.eventRepo.addEvent(e)
		s.userRepo.getByIDErr = errors.New("the account must not be read")

		w := register(t, s, e.ID, uuid.NewString(), nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_REGISTRATION_STAGE", jsonBody(t, w)["code"])
	})

	t.Run("[INS-03][INS-E3] the pause is checked before reading the account", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		e.IsPaused = true
		s.eventRepo.addEvent(e)
		s.userRepo.getByIDErr = errors.New("the account must not be read")

		w := register(t, s, e.ID, uuid.NewString(), nil)
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Equal(t, "EVENT_PAUSED", jsonBody(t, w)["code"])
	})

	t.Run("[INS-E4][INS-03] the account of the session is the author's: 400 CREATOR_CANNOT_REGISTER, before the verification", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, authorID := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		author := &participant.User{ID: authorID, Name: "Author", Email: "author@example.com", Role: participant.RoleParticipant}
		s.userRepo.addUser(author) // unverified: the author check comes first

		w := register(t, s, e.ID, authorID.String(), nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "CREATOR_CANNOT_REGISTER", jsonBody(t, w)["code"])
	})

	t.Run("[INS-E5][INS-03] the account is already registered: 409 ALREADY_REGISTERED, before the verification", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		existing := participant.NewParticipant("Existing", "Person", "existing@example.com") // unverified, registered before #639
		s.userRepo.addUser(existing)
		s.eventRepo.byParticipant[existing.ID.String()] = []*event.Event{e}

		w := register(t, s, e.ID, existing.ID.String(), nil)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Equal(t, "ALREADY_REGISTERED", jsonBody(t, w)["code"])
	})

	t.Run("[INS-03][INS-E6] the quota is checked after the verification", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		maxP := 1
		e.MaxParticipants = &maxP
		s.eventRepo.addEvent(e)
		existing := verifiedParticipant(s.userRepo, "Existing", "existing@example.com")
		s.userRepo.setEventParticipants(e.ID.String(), []*participant.UserWithEventRole{{User: *existing, EventRole: "participant"}})

		unverified := participant.NewParticipant("Ana", "", "ana@example.com")
		s.userRepo.addUser(unverified)
		w := register(t, s, e.ID, unverified.ID.String(), nil)
		assert.Equal(t, "EMAIL_NOT_VERIFIED", jsonBody(t, w)["code"], "an unverified account hears about the verification, not the quota")

		ana := verifiedParticipant(s.userRepo, "Ana", "ana2@example.com")
		w = register(t, s, e.ID, ana.ID.String(), nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", jsonBody(t, w)["code"])
	})

	t.Run("[INS-03][INS-E6] the quota defaults to twenty", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent() // MaxParticipants left nil -> default 20
		s.eventRepo.addEvent(e)
		existingUsers := make([]*participant.UserWithEventRole, 20)
		for i := 0; i < 20; i++ {
			u := participant.NewParticipant("P", "P", uuid.NewString()+"@example.com")
			existingUsers[i] = &participant.UserWithEventRole{User: *u, EventRole: "participant"}
		}
		s.userRepo.setEventParticipants(e.ID.String(), existingUsers)
		ana := verifiedParticipant(s.userRepo, "Ana", "new21@example.com")

		w := register(t, s, e.ID, ana.ID.String(), nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
		assert.Equal(t, float64(20), resp["max_participants"])
	})

	t.Run("[INS-E6][GAR-12] a full event found under the event lock answers 400 MAX_PARTICIPANTS_REACHED with the count and the capacity found there", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		s.eventRepo.registerErr = &postgres.CapacityReachedError{Count: 4, Capacity: 4}
		ana := verifiedParticipant(s.userRepo, "Ana", "ana@example.com")

		w := register(t, s, e.ID, ana.ID.String(), nil)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
		assert.Equal(t, "Maximum number of participants reached for this event", resp["error"])
		assert.Equal(t, float64(4), resp["current_count"])
		assert.Equal(t, float64(4), resp["max_participants"])
	})

	t.Run("[INS-E5][GAR-12] a registration of the same account found under the event lock answers 409 ALREADY_REGISTERED", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		s.eventRepo.registerErr = postgres.ErrAlreadyRegistered
		ana := verifiedParticipant(s.userRepo, "Ana", "ana@example.com")

		w := register(t, s, e.ID, ana.ID.String(), nil)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Equal(t, "ALREADY_REGISTERED", jsonBody(t, w)["code"])
	})

	t.Run("[INS-E19] a failure saving the registration answers 500 REGISTRATION_ERROR without the internal error", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		s.eventRepo.registerErr = errors.New("connection refused")
		ana := verifiedParticipant(s.userRepo, "Ana", "ana@example.com")

		w := register(t, s, e.ID, ana.ID.String(), nil)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "REGISTRATION_ERROR", jsonBody(t, w)["code"])
		assert.NotContains(t, w.Body.String(), "connection refused")
	})

	t.Run("[INS-E19] a failure reading the account answers 500 RETRIEVAL_ERROR", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e, _ := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		s.userRepo.getByIDErr = errors.New("connection refused")

		w := register(t, s, e.ID, uuid.NewString(), nil)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "RETRIEVAL_ERROR", jsonBody(t, w)["code"])
	})
}

// ---------------------------------------------------------------------------
// DeleteEvent — always returns 501, but only after validating
// ---------------------------------------------------------------------------

func TestDeleteEvent_ReturnsNotImplementedAfterValidation(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodDelete, s.handler.DeleteEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusNotImplemented, w.Code)
}

func TestDeleteEvent_RejectsWrongStageBeforeNotImplemented(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageVoting
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodDelete, s.handler.DeleteEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_DELETE_STAGE", jsonBody(t, w)["code"])
}

// ---------------------------------------------------------------------------
// CancelEvent / PauseEvent
// ---------------------------------------------------------------------------

func TestCancelEvent_RejectsAlreadyCancelled(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.IsCancelled = true
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodPatch, s.handler.CancelEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "ALREADY_CANCELLED", jsonBody(t, w)["code"])
}

func TestCancelEvent_Success(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodPatch, s.handler.CancelEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated, _ := s.eventRepo.GetByID(e.ID.String())
	assert.True(t, updated.IsCancelled)
}

func TestPauseEvent_RejectsCancelledEvent(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.IsCancelled = true
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodPatch, s.handler.PauseEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "EVENT_CANCELLED", jsonBody(t, w)["code"])
}

func TestPauseEvent_TogglesState(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	s.eventRepo.addEvent(e)

	w1 := performRequest(t, http.MethodPatch, s.handler.PauseEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)
	require.Equal(t, http.StatusOK, w1.Code, w1.Body.String())
	assert.Equal(t, "EVENT_PAUSED", jsonBody(t, w1)["code"])

	w2 := performRequest(t, http.MethodPatch, s.handler.PauseEvent,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)
	require.Equal(t, http.StatusOK, w2.Code, w2.Body.String())
	assert.Equal(t, "EVENT_RESUMED", jsonBody(t, w2)["code"])
}

// ---------------------------------------------------------------------------
// GetShareableEventInfo — truncation and URL building
// ---------------------------------------------------------------------------

func TestGetShareableEventInfo_TruncatesLongDescription(t *testing.T) {
	s := newTestEventHandlerSet()
	longDesc := make([]byte, 250)
	for i := range longDesc {
		longDesc[i] = 'a'
	}
	e := event.NewEvent("Event", string(longDesc), uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageParticipation
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodGet, s.handler.GetShareableEventInfo,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	desc := data["description"].(string)
	assert.LessOrEqual(t, len(desc), 200)
	assert.Contains(t, desc, "...")
}

func TestGetShareableEventInfo_KeepsShortDescriptionUnchanged(t *testing.T) {
	s := newTestEventHandlerSet()
	e := event.NewEvent("Event", "short description", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	e.Stage = event.StageParticipation
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodGet, s.handler.GetShareableEventInfo,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	assert.Equal(t, "short description", data["description"])
}

// ---------------------------------------------------------------------------
// GetAllEvents — pagination and stage filtering
// ---------------------------------------------------------------------------

func TestGetAllEvents_FiltersByStage(t *testing.T) {
	s := newTestEventHandlerSet()
	creationEvent := event.NewEvent("Creation Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	votingEvent := event.NewEvent("Voting Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	votingEvent.Stage = event.StageVoting
	s.eventRepo.addEvent(creationEvent)
	s.eventRepo.addEvent(votingEvent)

	w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "stage=voting", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].([]interface{})
	require.Len(t, data, 1)
	assert.Equal(t, "Voting Event", data[0].(map[string]interface{})["name"])
}

func TestGetAllEvents_RejectsInvalidStageFilter(t *testing.T) {
	s := newTestEventHandlerSet()
	w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "stage=not-a-stage", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_STAGE_FILTER", jsonBody(t, w)["code"])
}

func TestGetAllEvents_PaginatesResults(t *testing.T) {
	s := newTestEventHandlerSet()
	for i := 0; i < 15; i++ {
		e := event.NewEvent(uuid.NewString(), "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
		e.Stage = event.StageParticipation
		s.eventRepo.addEvent(e)
	}

	w := performRequest(t, http.MethodGet, s.handler.GetAllEvents, nil, "page=2&limit=10", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	data := resp["data"].([]interface{})
	assert.Len(t, data, 5) // 15 total, page 2 of size 10 -> remaining 5
	pagination := resp["pagination"].(map[string]interface{})
	assert.Equal(t, float64(15), pagination["total"])
	assert.Equal(t, float64(2), pagination["total_pages"])
}

func attachmentFor(eventID, participantID uuid.UUID) *attachment.Attachment {
	return attachment.NewAttachment(eventID, participantID, "f.jpg", "photo.jpg", "/tmp/f.jpg", "image/jpeg", 1024, "")
}

// ---------------------------------------------------------------------------
// UpdateEventStage → results: the stage change and the stored results are written
// together or not at all (RES-01, GAR-17), because the public GET that serves
// visitors is read-only.
// ---------------------------------------------------------------------------

type publishFixture struct {
	event       *event.Event
	users       []*participant.User
	configRepo  *mockVotingConfigurationRepository
	resultsRepo *mockVotingResultsRepository
}

// seedPublishable builds an event in voting with four inscribed evaluators, each with a proposal
// and an assignment of two others' proposals. The first `completed` of them sent their whole
// ranking; the next one sent a single vote, which leaves its ranking incomplete.
func seedPublishable(s *testEventHandlerSet, completed int) publishFixture {
	f := publishFixture{configRepo: newMockVotingConfigurationRepository(), resultsRepo: newMockVotingResultsRepository()}
	useVoteHandler(s, NewDistributedVoteHandler(
		s.voteRepo, s.eventRepo, s.attachmentRepo, s.userRepo, f.configRepo, f.resultsRepo,
		&config.Config{}, nil,
	))

	f.event = event.NewEvent("Event", "desc", uuid.New(), time.Now(), time.Now().AddDate(0, 0, 5), "org")
	f.event.Stage = event.StageVoting
	s.eventRepo.addEvent(f.event)

	f.users = make([]*participant.User, 4)
	roles := make([]*participant.UserWithEventRole, 4)
	attachments := make([]*attachment.Attachment, 4)
	for i := range f.users {
		f.users[i] = participant.NewParticipant("P", "articipant", uuid.NewString()+"@example.com")
		s.userRepo.addUser(f.users[i])
		roles[i] = &participant.UserWithEventRole{User: *f.users[i], EventRole: "participant"}
		attachments[i] = attachmentFor(f.event.ID, f.users[i].ID)
		s.attachmentRepo.addAttachment(attachments[i])
	}
	s.userRepo.setEventParticipants(f.event.ID.String(), roles)
	f.configRepo.byEvent[f.event.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: f.event.ID, AttachmentsPerEvaluator: 2,
		QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, MinEvaluationsPerFile: 1,
	}
	for i, u := range f.users {
		a := vote.NewAssignment(f.event.ID, u.ID, []uuid.UUID{attachments[(i+1)%4].ID, attachments[(i+2)%4].ID})
		s.voteRepo.assignments[a.ID.String()] = a
		ids := a.GetAttachmentUUIDs()
		switch {
		case i < completed:
			a.MarkCompleted()
		case i == completed:
			ids = ids[:1] // a partial ranking
		default:
			continue
		}
		for rank, id := range ids {
			s.voteRepo.votes = append(s.voteRepo.votes, &vote.Vote{
				ID: uuid.New(), EventID: f.event.ID, AssignmentID: a.ID, VoterID: u.ID,
				AttachmentID: id, RankPosition: rank + 1,
			})
		}
	}
	return f
}

// assertStillInVoting checks that a refused publication left nothing behind: the event in voting,
// no stored results and nobody notified.
func assertStillInVoting(t *testing.T, s *testEventHandlerSet, f publishFixture) {
	t.Helper()
	stored, ok := s.eventRepo.events[f.event.ID.String()]
	require.True(t, ok)
	assert.Equal(t, event.StageVoting, stored.Stage, "the event stays in voting")
	assert.Empty(t, f.resultsRepo.byEvent, "no results are stored")
	assert.Empty(t, s.notifRepo.byRecipient(notification.TypeStageChanged), "nobody is notified")
}

func TestUpdateEventStage_PublishesResultsTogetherWithTheStage(t *testing.T) {
	t.Run("[RES-01][GAR-17] with one completed ranking of four the results are stored with the stage change", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 1)

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "STAGE_UPDATED", resp["code"])
		assert.Equal(t, map[string]interface{}{"from": "voting", "to": "results"}, resp["transition"])
		assert.Equal(t, event.StageResult, s.eventRepo.events[f.event.ID.String()].Stage)
		stored, err := f.resultsRepo.GetByEventID(f.event.ID.String())
		require.NoError(t, err)
		require.NotNil(t, stored, "entering the results stage must leave a stored ranking behind")
		assert.Equal(t, 4, stored.TotalParticipants)
		assert.Equal(t, 2, stored.TotalVotes, "the partial ranking is discarded")
		assert.Len(t, s.notifRepo.byRecipient(notification.TypeStageChanged), 4)
		assert.Equal(t, 1, s.setupRepo.publishCalls, "the stage is written inside PublishResults")
		assert.Zero(t, s.eventRepo.stageUpdates)
	})
}

func TestUpdateEventStage_RefusesToPublishWithoutCompletedRankings(t *testing.T) {
	t.Run("[RES-E6][RES-01][DEC-12] with only a partial ranking the api answers 409 NO_COMPLETED_RANKINGS and the event stays in voting", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 0)

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "NO_COMPLETED_RANKINGS", jsonBody(t, w)["code"])
		assertStillInVoting(t, s, f)
	})

	t.Run("[RES-E6][DEC-12] with no vote at all the api answers 409 NO_COMPLETED_RANKINGS", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 0)
		s.voteRepo.votes = nil

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "NO_COMPLETED_RANKINGS", jsonBody(t, w)["code"])
		assertStillInVoting(t, s, f)
	})
}

func TestUpdateEventStage_KeepsVotingWhenTheCalculationFails(t *testing.T) {
	t.Run("[RES-E7][RES-01][GAR-17] when storing the results fails the api answers 500 RESULTS_CALCULATION_ERROR and the event stays in voting", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 2)
		f.resultsRepo.createErr = errors.New("connection reset")

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "RESULTS_CALCULATION_ERROR", jsonBody(t, w)["code"])
		assertStillInVoting(t, s, f)
	})

	t.Run("[RES-E7][GAR-17] when the calculation cannot run the api answers 500 RESULTS_CALCULATION_ERROR", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 2)
		delete(f.configRepo.byEvent, f.event.ID.String())

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "RESULTS_CALCULATION_ERROR", jsonBody(t, w)["code"])
		assertStillInVoting(t, s, f)
	})

	t.Run("[RES-E7] without a results calculator the event stays in voting", func(t *testing.T) {
		s := newTestEventHandlerSet()
		e := newEventInStage(s, event.StageVoting)
		seedInscribed(s, e, 3)

		w := patchStage(t, s, e.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "RESULTS_CALCULATION_ERROR", jsonBody(t, w)["code"])
		assert.Equal(t, event.StageVoting, s.eventRepo.events[e.ID.String()].Stage)
		assert.Empty(t, s.notifRepo.byRecipient(notification.TypeStageChanged))
	})
}

func TestUpdateEventStage_SecondPublicationIsAnInvalidTransition(t *testing.T) {
	t.Run("[EVE-E11][GAR-17] when another request published the event first the api answers 400 INVALID_TRANSITION and notifies nobody again", func(t *testing.T) {
		s := newTestEventHandlerSet()
		f := seedPublishable(s, 1)
		// The other request commits between this one's read of the event and its lock.
		s.setupRepo.PublishResultsFunc = func(eventID string, _ postgres.ResultsCalculator) (*vote.VotingResults, error) {
			s.eventRepo.events[eventID].Stage = event.StageResult
			return nil, postgres.ErrNotInVoting
		}

		w := patchStage(t, s, f.event.ID, map[string]interface{}{"stage": "results"})

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "INVALID_TRANSITION", resp["code"])
		assert.Equal(t, "results", resp["current_stage"])
		assert.Equal(t, "results", resp["requested_stage"])
		assert.Empty(t, s.notifRepo.byRecipient(notification.TypeStageChanged))
	})
}
