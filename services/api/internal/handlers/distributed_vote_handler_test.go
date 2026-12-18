package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// testHandlerSet bundles all the mock repositories a DistributedVoteHandler
// needs, so each test can configure only the ones it cares about.
type testHandlerSet struct {
	eventRepo      *mockEventRepository
	userRepo       *mockUserRepository
	attachmentRepo *mockAttachmentRepository
	voteRepo       *mockVoteRepository
	configRepo     *mockVotingConfigurationRepository
	resultsRepo    *mockVotingResultsRepository
	notifRepo      *mockNotificationRepository
	handler        *DistributedVoteHandler
}

func newTestHandlerSet() *testHandlerSet {
	s := &testHandlerSet{
		eventRepo:      newMockEventRepository(),
		userRepo:       newMockUserRepository(),
		attachmentRepo: newMockAttachmentRepository(),
		voteRepo:       newMockVoteRepository(),
		configRepo:     newMockVotingConfigurationRepository(),
		resultsRepo:    newMockVotingResultsRepository(),
		notifRepo:      newMockNotificationRepository(),
	}
	s.handler = NewDistributedVoteHandler(
		s.voteRepo, s.eventRepo, s.attachmentRepo, s.userRepo, s.configRepo, s.resultsRepo,
		&config.Config{}, notification.NewService(s.notifRepo),
	)
	return s
}

// performRequest builds a Gin context with the given path params and JSON
// body, invokes handlerFunc, and returns the recorded response.
func performRequest(t *testing.T, method string, handlerFunc gin.HandlerFunc, params gin.Params, query string, body interface{}) *httptest.ResponseRecorder {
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

	url := "/test"
	if query != "" {
		url += "?" + query
	}
	req := httptest.NewRequest(method, url, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Params = params

	handlerFunc(c)
	return w
}

func jsonBody(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var out map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &out)
	require.NoError(t, err, "response body: %s", w.Body.String())
	return out
}

func newParticipationEvent() *event.Event {
	e := event.NewEvent("Test Event", "desc", uuid.New(), time.Now(), time.Now().Add(48*time.Hour), "org")
	e.Stage = event.StageParticipation
	return e
}

func newVotingEvent() *event.Event {
	e := event.NewEvent("Test Event", "desc", uuid.New(), time.Now(), time.Now().Add(48*time.Hour), "org")
	e.Stage = event.StageVoting
	return e
}

func addParticipants(s *testHandlerSet, eventID uuid.UUID, n int) []*participant.User {
	users := make([]*participant.User, n)
	roles := make([]*participant.UserWithEventRole, n)
	for i := 0; i < n; i++ {
		u := participant.NewParticipant("P", "articipant", uuid.NewString()+"@example.com")
		s.userRepo.addUser(u)
		s.eventRepo.byParticipant[u.ID.String()] = append(s.eventRepo.byParticipant[u.ID.String()], s.eventRepo.events[eventID.String()])
		users[i] = u
		roles[i] = &participant.UserWithEventRole{User: *u, EventRole: "participant"}
	}
	s.userRepo.setEventParticipants(eventID.String(), roles)
	return users
}

func addAttachments(s *testHandlerSet, eventID uuid.UUID, owners []*participant.User) []*attachment.Attachment {
	out := make([]*attachment.Attachment, len(owners))
	for i, owner := range owners {
		a := attachment.NewAttachment(eventID, owner.ID, "f.jpg", "photo.jpg", "/tmp/f.jpg", "image/jpeg", 1024, "")
		s.attachmentRepo.addAttachment(a)
		out[i] = a
	}
	return out
}

// ---------------------------------------------------------------------------
// CreateVotingConfiguration
// ---------------------------------------------------------------------------

func TestCreateVotingConfiguration_Success(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	addAttachments(s, e.ID, users)

	body := map[string]interface{}{
		"attachments_per_evaluator": 2,
		"min_evaluations_per_file":  1,
		"adjustment_magnitude":      1,
	}
	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "CONFIG_CREATED", resp["code"])
}

func TestCreateVotingConfiguration_RejectsInvalidEventID(t *testing.T) {
	s := newTestHandlerSet()
	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: "not-a-uuid"}}, "", map[string]interface{}{"attachments_per_evaluator": 2})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"])
}

func TestCreateVotingConfiguration_RejectsWrongStage(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	e.Stage = event.StageCreation
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 1, "adjustment_magnitude": 3})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_EVENT_STAGE", jsonBody(t, w)["code"])
}

func TestCreateVotingConfiguration_RejectsWhenAlreadyExists(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 1, "adjustment_magnitude": 3})

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "CONFIG_EXISTS", jsonBody(t, w)["code"])
}

func TestCreateVotingConfiguration_RejectsFewerThanThreeProposals(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 5)
	addAttachments(s, e.ID, users[:2]) // 5 inscribed, only 2 proposals

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 2})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := jsonBody(t, w)
	assert.Equal(t, "INSUFFICIENT_ATTACHMENTS", resp["code"])
	assert.Equal(t, float64(2), resp["current_count"])
	assert.Equal(t, float64(3), resp["required_minimum"])
}

func TestCreateVotingConfiguration_DefaultMinEvaluationsIsMinOfThreeAndM(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 4)
	addAttachments(s, e.ID, users[:3])

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 2})

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	assert.Equal(t, float64(2), data["attachments_per_evaluator"])
	assert.Equal(t, float64(2), data["min_evaluations_per_file"])
	assert.Equal(t, "balanced", data["quality_level"], "[VOT-02] without a level the configuration is balanced")
	assert.Equal(t, 0.7, data["quality_good_threshold"], "[VOT-02]")
	assert.Equal(t, 0.45, data["quality_bad_threshold"], "[VOT-02]")
	assert.Equal(t, float64(1), data["adjustment_magnitude"], "[VOT-02] recommended n for k=3, m=2")
	assert.Equal(t, float64(10), data["non_evaluator_penalty"], "[VOT-02] max(10, 2n)")
}

func TestCreateVotingConfiguration_DefaultAdjustmentAndPenaltyFollowKAndM(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 100)
	addAttachments(s, e.ID, users)

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 8})

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	saved := s.configRepo.byEvent[e.ID.String()]
	assert.Equal(t, 9, saved.AdjustmentMagnitude, "[VOT-02] k=100, m=8 gives n=9")
	assert.Equal(t, 18, saved.NonEvaluatorPenalty, "[VOT-02] max(10, 2·9)")
}

func TestCreateVotingConfiguration_RejectsAdjustmentAboveItsCap(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 30)
	addAttachments(s, e.ID, users)

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 8, "adjustment_magnitude": 4})

	assert.Equal(t, http.StatusBadRequest, w.Code, "[VOT-E5] n=4 is above max(1, floor(30/10))")
	assert.Equal(t, "MATH_CONSTRAINT_VIOLATION", jsonBody(t, w)["code"])
	assert.Empty(t, s.configRepo.byEvent)
}

func TestCreateVotingConfiguration_QualityLevel(t *testing.T) {
	create := func(t *testing.T, s *testHandlerSet, body map[string]interface{}) (*httptest.ResponseRecorder, string) {
		e := newParticipationEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 3)
		addAttachments(s, e.ID, users)
		return performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body), e.ID.String()
	}

	t.Run("[VOT-02] the separate step stores the chosen level with its thresholds", func(t *testing.T) {
		s := newTestHandlerSet()
		w, eventID := create(t, s, map[string]interface{}{"attachments_per_evaluator": 2, "quality_level": "strict"})
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]interface{})
		assert.Equal(t, "strict", data["quality_level"])
		saved := s.configRepo.byEvent[eventID]
		require.NotNil(t, saved.QualityLevel)
		assert.Equal(t, vote.QualityStrict, *saved.QualityLevel)
		assert.Equal(t, 0.8, saved.QualityGoodThreshold)
		assert.Equal(t, 0.55, saved.QualityBadThreshold)
	})

	for name, body := range map[string]map[string]interface{}{
		"[VOT-E3] a level that is not one of the three": {"attachments_per_evaluator": 2, "quality_level": "medium"},
		"[VOT-E3] a request with thresholds":            {"attachments_per_evaluator": 2, "quality_good_threshold": 0.65, "quality_bad_threshold": 0.6},
		"[VOT-E3] a request with a null threshold":      {"attachments_per_evaluator": 2, "quality_bad_threshold": nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestHandlerSet()
			w, _ := create(t, s, body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Equal(t, "INVALID_THRESHOLDS", jsonBody(t, w)["code"])
			assert.Empty(t, s.configRepo.byEvent)
		})
	}
}

func TestCreateVotingConfiguration_RejectsMExceedingConflictOfInterestBound(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	addAttachments(s, e.ID, users) // 3 attachments -> max evaluable per participant = 2

	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
		map[string]interface{}{"attachments_per_evaluator": 3, "min_evaluations_per_file": 1, "adjustment_magnitude": 3})

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "M_EXCEEDS_EVALUABLE", jsonBody(t, w)["code"])
}

// TestCreateVotingConfiguration_AppliesSmartDefaults_ForThresholds verifies
// quality thresholds default correctly when omitted (bind as 0).
func TestCreateVotingConfiguration_AppliesSmartDefaults_ForThresholds(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 4)
	addAttachments(s, e.ID, users)

	body := map[string]interface{}{
		"attachments_per_evaluator": 3,
		"adjustment_magnitude":      1,
		"min_evaluations_per_file":  2,
	}
	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	saved := s.configRepo.byEvent[e.ID.String()]
	require.NotNil(t, saved)
	assert.Equal(t, 0.7, saved.QualityGoodThreshold, "[VOT-02]")
	assert.Equal(t, 0.45, saved.QualityBadThreshold, "[VOT-02]")
	assert.Equal(t, 1, saved.AdjustmentMagnitude)
	assert.Equal(t, 2, saved.MinEvaluationsPerFile)
}

// TestCreateVotingConfiguration_AppliesSmartDefaults_ForMagnitudeAndMinEval is
// a regression test for a bug found while writing this suite:
// CreateVotingConfiguration has smart-default logic for AdjustmentMagnitude
// and MinEvaluationsPerFile ("if config.AdjustmentMagnitude == 0 { ... = 3
// }"), but the request struct's `binding:"min=1"` tag on both fields used to
// make ShouldBindJSON reject the request with 400 before that code could
// ever see a zero value - a client omitting either field (reasonably
// expecting the documented default) got a validation error instead.
//
// Both tags are now `omitempty,min=1,max=N`, so an omitted/zero value skips
// the min check and reaches the default block, while an explicit out-of-range
// value (e.g. 0 sent as significant, or negative) is still rejected.
func TestCreateVotingConfiguration_AppliesSmartDefaults_ForMagnitudeAndMinEval(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 4)
	addAttachments(s, e.ID, users)

	// Omit adjustment_magnitude and min_evaluations_per_file entirely.
	body := map[string]interface{}{"attachments_per_evaluator": 3}
	w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	saved := s.configRepo.byEvent[e.ID.String()]
	require.NotNil(t, saved)
	assert.Equal(t, 1, saved.AdjustmentMagnitude, "[VOT-02] recommended n for k=4, m=3")
	assert.Equal(t, 3, saved.MinEvaluationsPerFile)
}

// ---------------------------------------------------------------------------
// GenerateAssignments
// ---------------------------------------------------------------------------

func TestGenerateAssignmentsHandler_Success(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 4)
	addAttachments(s, e.ID, users)
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 3,
		QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45,
		AdjustmentMagnitude: 1, MinEvaluationsPerFile: 1,
	}

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	saved, err := s.voteRepo.GetAssignmentsByEventID(e.ID.String())
	require.NoError(t, err)
	assert.Len(t, saved, 4)
}

func TestGenerateAssignmentsHandler_RejectsWrongStage(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent() // must be exactly StageVoting, not Participation
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_EVENT_STAGE", jsonBody(t, w)["code"])
}

func TestGenerateAssignmentsHandler_RejectsWhenAssignmentsExist(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	existing := vote.NewAssignment(e.ID, uuid.New(), []uuid.UUID{uuid.New()})
	s.voteRepo.assignments[existing.ID.String()] = existing

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "ASSIGNMENTS_EXIST", jsonBody(t, w)["code"])
}

func TestGenerateAssignmentsHandler_RejectsMissingConfig(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	addAttachments(s, e.ID, users)
	// No voting configuration created.

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "CONFIG_NOT_FOUND", jsonBody(t, w)["code"])
}

func TestGenerateAssignmentsHandler_OnlyParticipantsWithProposalEvaluate(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 5)
	addAttachments(s, e.ID, users[:3]) // 5 inscribed, 3 proposals
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 2,
		QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45,
		AdjustmentMagnitude: 1, MinEvaluationsPerFile: 2,
	}

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "ASSIGNMENTS_GENERATED", resp["code"])
	data := resp["data"].(map[string]interface{})
	assert.Equal(t, float64(3), data["assignments_count"])
	assert.Equal(t, float64(3), data["total_participants"])
	assert.Equal(t, float64(3), data["total_attachments"])
	assert.Equal(t, float64(6), data["total_evaluations"])
	assert.Equal(t, float64(2), data["attachments_per_evaluator"])

	saved, err := s.voteRepo.GetAssignmentsByEventID(e.ID.String())
	require.NoError(t, err)
	withProposal := map[uuid.UUID]bool{}
	for _, u := range users[:3] {
		withProposal[u.ID] = true
	}
	for _, a := range saved {
		assert.True(t, withProposal[a.ParticipantID], "assignment for a participant without proposal")
	}
}

func TestGenerateAssignmentsHandler_RejectsFewerThanThreeProposals(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 5)
	addAttachments(s, e.ID, users[:2])
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 1,
		QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3,
		AdjustmentMagnitude: 3, MinEvaluationsPerFile: 1,
	}

	w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := jsonBody(t, w)
	assert.Equal(t, "INSUFFICIENT_ATTACHMENTS", resp["code"])
	assert.Equal(t, float64(2), resp["current_count"])
	assert.Equal(t, float64(3), resp["required_minimum"])
}

// ---------------------------------------------------------------------------
// GetParticipantAssignment
// ---------------------------------------------------------------------------

func TestGetParticipantAssignment_RejectsNonParticipant(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	stranger := uuid.New() // never registered for the event

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: stranger.String()}}, "", nil)

	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestGetParticipantAssignment_RejectsWrongStage(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: uuid.New().String()}}, "", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "participation", jsonBody(t, w)["current_stage"])
}

// ---------------------------------------------------------------------------
// SubmitRankingVotes — this is the endpoint behind the "what if a participant
// doesn't vote" scenario: it's what marks an assignment IsCompleted.
// ---------------------------------------------------------------------------

func setupVotingScenario(t *testing.T, s *testHandlerSet) (e *event.Event, p *participant.User, assignment *vote.Assignment, attachments []*attachment.Attachment) {
	t.Helper()
	e = newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 2)
	p = users[0]
	attachments = addAttachments(s, e.ID, users)

	assignment = vote.NewAssignment(e.ID, p.ID, []uuid.UUID{attachments[0].ID, attachments[1].ID})
	s.voteRepo.assignments[assignment.ID.String()] = assignment
	return
}

func TestSubmitRankingVotes_CompletesAssignmentWhenAllAttachmentsRanked(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, attachments := setupVotingScenario(t, s)

	body := map[string]interface{}{
		"assignment_id": assignment.ID.String(),
		"rankings": []map[string]interface{}{
			{"attachment_id": attachments[0].ID.String(), "rank": 1},
			{"attachment_id": attachments[1].ID.String(), "rank": 2},
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	updated, err := s.voteRepo.GetAssignmentByParticipant(e.ID.String(), p.ID.String())
	require.NoError(t, err)
	assert.True(t, updated.IsCompleted, "assignment should be marked completed once every attachment is ranked")
	assert.NotNil(t, updated.CompletedAt)
}

func TestSubmitRankingVotes_RejectsPartialRanking(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, attachments := setupVotingScenario(t, s)

	// Only one of the two assigned attachments: the other would be left without a vote.
	body := map[string]interface{}{
		"assignment_id": assignment.ID.String(),
		"rankings": []map[string]interface{}{
			{"attachment_id": attachments[0].ID.String(), "rank": 1},
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "The ranking must include every assigned proposal exactly once", resp["error"])
	assert.EqualValues(t, 2, resp["expected"])
	assert.EqualValues(t, 1, resp["received"])
	assert.Empty(t, s.voteRepo.replaceCalls)
	assert.False(t, assignment.IsCompleted)
}

func TestSubmitRankingVotes_RejectsRepeatedAttachment(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, attachments := setupVotingScenario(t, s)
	id := attachments[1].ID.String()

	// Audit example: one proposal twice and the other one left out. The second spelling differs
	// only in letter case, which still names the same proposal.
	for name, second := range map[string]string{"same spelling": id, "upper case": strings.ToUpper(id)} {
		t.Run(name, func(t *testing.T) {
			body := map[string]interface{}{
				"assignment_id": assignment.ID.String(),
				"rankings": []map[string]interface{}{
					{"attachment_id": id, "rank": 1},
					{"attachment_id": second, "rank": 2},
				},
			}
			w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
				gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Contains(t, jsonBody(t, w)["error"], "Duplicate attachment in ranking")
			assert.Empty(t, s.voteRepo.replaceCalls)
		})
	}
}

func TestSubmitRankingVotes_RejectsDuplicateRanks(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, attachments := setupVotingScenario(t, s)

	body := map[string]interface{}{
		"assignment_id": assignment.ID.String(),
		"rankings": []map[string]interface{}{
			{"attachment_id": attachments[0].ID.String(), "rank": 1},
			{"attachment_id": attachments[1].ID.String(), "rank": 1},
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSubmitRankingVotes_RejectsNonConsecutiveRanks(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, attachments := setupVotingScenario(t, s)

	body := map[string]interface{}{
		"assignment_id": assignment.ID.String(),
		"rankings": []map[string]interface{}{
			{"attachment_id": attachments[0].ID.String(), "rank": 1},
			{"attachment_id": attachments[1].ID.String(), "rank": 3}, // skips 2
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSubmitRankingVotes_RejectsAttachmentNotInAssignment(t *testing.T) {
	s := newTestHandlerSet()
	e, p, assignment, _ := setupVotingScenario(t, s)
	foreignAttachment := attachment.NewAttachment(e.ID, uuid.New(), "x.jpg", "x.jpg", "/tmp/x.jpg", "image/jpeg", 10, "")
	s.attachmentRepo.addAttachment(foreignAttachment)

	body := map[string]interface{}{
		"assignment_id": assignment.ID.String(),
		"rankings": []map[string]interface{}{
			{"attachment_id": foreignAttachment.ID.String(), "rank": 1},
			{"attachment_id": assignment.AttachmentIDs[0], "rank": 2},
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSubmitRankingVotes_RejectsMismatchedAssignmentID(t *testing.T) {
	s := newTestHandlerSet()
	e, p, _, attachments := setupVotingScenario(t, s)

	body := map[string]interface{}{
		"assignment_id": uuid.New().String(), // does not match participant's real assignment
		"rankings": []map[string]interface{}{
			{"attachment_id": attachments[0].ID.String(), "rank": 1},
		},
	}
	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, "", body)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// GetDistributedResults — the endpoint discussed earlier: does it require
// every participant to have voted before results can be calculated? (No.)
// ---------------------------------------------------------------------------

func TestGetDistributedResults_SucceedsWithPartialVoting(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	attachments := addAttachments(s, e.ID, users)
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 2,
		QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, MinEvaluationsPerFile: 1,
	}

	// Only users[0] voted; users[1] and users[2] never submitted anything.
	s.voteRepo.votes = append(s.voteRepo.votes, &vote.Vote{
		ID: uuid.New(), EventID: e.ID, VoterID: users[0].ID,
		AttachmentID: attachments[1].ID, RankPosition: 1,
	})
	incomplete1 := vote.NewAssignment(e.ID, users[1].ID, []uuid.UUID{attachments[0].ID})
	incomplete2 := vote.NewAssignment(e.ID, users[2].ID, []uuid.UUID{attachments[2].ID})
	complete := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{attachments[1].ID})
	complete.MarkCompleted()
	s.voteRepo.assignments[incomplete1.ID.String()] = incomplete1
	s.voteRepo.assignments[incomplete2.ID.String()] = incomplete2
	s.voteRepo.assignments[complete.ID.String()] = complete

	w := performRequest(t, http.MethodGet, s.handler.GetDistributedResults,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String(),
		"results must be computable even when some participants never voted")

	resp := jsonBody(t, w)
	data := resp["data"].(map[string]interface{})
	assert.NotEmpty(t, data["global_ranking"])
}

func TestGetDistributedResults_UsesTheStoredThresholds(t *testing.T) {
	t.Run("[779-AC-02][RES-04] the recalculation uses the thresholds stored when the voting opened, not the deploy's current ones", func(t *testing.T) {
		s := newTestHandlerSet()
		// The deploy changed the strict level after the voting opened: with 0.9 and 0.4, an
		// evaluator with Q = 0.5 would be neutral.
		s.handler.config.Quality.Levels = vote.DefaultQualityLevels()
		s.handler.config.Quality.Levels.Strict = vote.QualityThresholds{Good: 0.9, Bad: 0.4}
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 4)
		attachments := addAttachments(s, e.ID, users)
		strict := vote.QualityStrict
		s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
			ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 3, QualityLevel: &strict,
			QualityGoodThreshold: 0.8, QualityBadThreshold: 0.55, AdjustmentMagnitude: 1, MinEvaluationsPerFile: 3,
			NonEvaluatorSanction: vote.SanctionExclusion, NonEvaluatorPenalty: 10,
		}
		// The paper's main case: a ranks B, C, D; b ranks A, C, D; c ranks A, B, D; d ranks C, A, B.
		// Without one's own votes, Q is 0.5 for a, 1 for b and c, and 0 for d (RES-03).
		order := [][]int{{1, 2, 3}, {0, 2, 3}, {0, 1, 3}, {2, 0, 1}}
		for i, ranked := range order {
			ids := make([]uuid.UUID, len(ranked))
			for pos, owner := range ranked {
				ids[pos] = attachments[owner].ID
			}
			a := vote.NewAssignment(e.ID, users[i].ID, ids)
			a.MarkCompleted()
			s.voteRepo.assignments[a.ID.String()] = a
			for pos, owner := range ranked {
				s.voteRepo.votes = append(s.voteRepo.votes, &vote.Vote{
					ID: uuid.New(), EventID: e.ID, AssignmentID: a.ID, VoterID: users[i].ID,
					AttachmentID: attachments[owner].ID, RankPosition: pos + 1,
				})
			}
		}

		w := performRequest(t, http.MethodPost, s.handler.GetDistributedResults,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]interface{})
		require.EqualValues(t, 0.5, data["participant_qualities"].(map[string]interface{})[users[0].ID.String()])
		for _, row := range data["adjusted_ranking"].([]interface{}) {
			r := row.(map[string]interface{})
			if r["attachment_id"] == attachments[0].ID.String() {
				assert.Equal(t, vote.AdjustmentBadEvaluator, r["adjustment_reason"],
					"Q = 0.5 is at or below the stored bad threshold 0.55")
				return
			}
		}
		t.Fatalf("proposal A missing from %v", data["adjusted_ranking"])
	})
}

func TestGetDistributedResults_RejectsWrongStage(t *testing.T) {
	// Voting included: recalculating while people still rank would show them the consensus.
	for name, e := range map[string]*event.Event{"participation": newParticipationEvent(), "voting": newVotingEvent()} {
		t.Run(name, func(t *testing.T) {
			s := newTestHandlerSet()
			s.eventRepo.addEvent(e)
			s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

			w := performRequest(t, http.MethodPost, s.handler.GetDistributedResults,
				gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Empty(t, s.resultsRepo.byEvent, "nothing may be calculated or stored before results")
		})
	}
}

func TestGetDistributedResults_FailsWhenTheResultsCannotBeStored(t *testing.T) {
	t.Run("[RES-E5] when storing the recalculated results fails the api answers 500 Failed to calculate results", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 3)
		attachments := addAttachments(s, e.ID, users)
		s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
			ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 2,
			QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, MinEvaluationsPerFile: 1,
		}
		complete := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{attachments[1].ID, attachments[2].ID})
		complete.MarkCompleted()
		s.voteRepo.assignments[complete.ID.String()] = complete
		for rank, id := range complete.GetAttachmentUUIDs() {
			s.voteRepo.votes = append(s.voteRepo.votes, &vote.Vote{
				ID: uuid.New(), EventID: e.ID, AssignmentID: complete.ID, VoterID: users[0].ID,
				AttachmentID: id, RankPosition: rank + 1,
			})
		}
		s.resultsRepo.createErr = errors.New("connection reset")

		w := performRequest(t, http.MethodPost, s.handler.GetDistributedResults,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "Failed to calculate results", jsonBody(t, w)["error"])
	})
}

func TestGetDistributedResults_RejectsMissingConfig(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodGet, s.handler.GetDistributedResults,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// ---------------------------------------------------------------------------
// GetStoredResults — public read-only view: never recalculates, only serves
// what CalculateAndStoreResults stored when the event entered results.
// ---------------------------------------------------------------------------

func newResultsEvent() *event.Event {
	e := event.NewEvent("Test Event", "desc", uuid.New(), time.Now(), time.Now().Add(48*time.Hour), "org")
	e.Stage = event.StageResult
	return e
}

func TestGetStoredResults_ReturnsStoredRankingWithoutRecalculating(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	s.resultsRepo.byEvent[e.ID.String()] = &vote.VotingResults{
		ID:                uuid.New(),
		EventID:           e.ID,
		GlobalRanking:     vote.AttachmentResultSlice{{AttachmentID: uuid.New(), Filename: "winner.pdf", MBCScore: 1}},
		AdjustedRanking:   vote.AttachmentResultSlice{{AttachmentID: uuid.New(), Filename: "winner.pdf", MBCScore: 1, AdjustedRank: 1, VoteCount: 1}},
		TotalParticipants: 3,
		TotalVotes:        3,
	}
	// No voting config and no votes on purpose: a read must succeed with just
	// the stored row.

	w := performRequest(t, http.MethodGet, s.handler.GetStoredResults,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	data := resp["data"].(map[string]interface{})
	ranking := data["adjusted_ranking"].([]interface{})
	require.Len(t, ranking, 1)
	assert.Equal(t, "winner.pdf", ranking[0].(map[string]interface{})["filename"])
}

// storedWithAdjustments stores results where two authors got an adjustment.
func storedWithAdjustments(s *testHandlerSet, e *event.Event) (good, bad uuid.UUID) {
	good, bad = uuid.New(), uuid.New()
	ranking := vote.AttachmentResultSlice{
		{AttachmentID: uuid.New(), ParticipantID: good, AdjustedRank: 1, Adjustment: 3, AdjustmentReason: vote.AdjustmentGoodEvaluator},
		{AttachmentID: uuid.New(), ParticipantID: bad, AdjustedRank: 2, Adjustment: -10, AdjustmentReason: vote.AdjustmentNonEvaluator, NonEvaluator: true},
	}
	s.resultsRepo.byEvent[e.ID.String()] = &vote.VotingResults{ID: uuid.New(), EventID: e.ID, GlobalRanking: ranking, AdjustedRanking: ranking}
	return good, bad
}

// getStoredAs calls GetStoredResults with an optional signed-in user (as OptionalJWTAuthMiddleware sets it).
func getStoredAs(t *testing.T, s *testHandlerSet, e *event.Event, userID uuid.UUID, role string) []interface{} {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: e.ID.String()}}
	if userID != uuid.Nil {
		c.Set("user_id", userID.String())
	}
	if role != "" {
		c.Set("user_role", participant.Role(role))
	}
	s.handler.GetStoredResults(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return jsonBody(t, w)["data"].(map[string]interface{})["adjusted_ranking"].([]interface{})
}

func TestGetStoredResults_HidesAdjustmentsFromVisitors(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	storedWithAdjustments(s, e)

	for _, item := range getStoredAs(t, s, e, uuid.Nil, "") {
		entry := item.(map[string]interface{})
		assert.NotContains(t, entry, "adjustment")
		assert.NotContains(t, entry, "adjustment_reason")
		assert.NotContains(t, entry, "non_evaluator")
	}
}

func TestGetStoredResults_ShowsEachParticipantOnlyTheirOwnAdjustment(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	good, _ := storedWithAdjustments(s, e)

	ranking := getStoredAs(t, s, e, good, "participant")
	own := ranking[0].(map[string]interface{})
	other := ranking[1].(map[string]interface{})
	assert.EqualValues(t, 3, own["adjustment"])
	assert.Equal(t, "good_evaluator", own["adjustment_reason"])
	assert.NotContains(t, other, "adjustment")
	assert.NotContains(t, other, "adjustment_reason")
	assert.NotContains(t, other, "non_evaluator")
}

func TestGetStoredResults_ShowsTheEventAuthorEveryAdjustment(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	storedWithAdjustments(s, e)

	for name, viewer := range map[string]struct {
		id   uuid.UUID
		role string
	}{"author": {e.AuthorID, "participant"}, "admin": {uuid.New(), "admin"}} {
		t.Run(name, func(t *testing.T) {
			ranking := getStoredAs(t, s, e, viewer.id, viewer.role)
			assert.EqualValues(t, 3, ranking[0].(map[string]interface{})["adjustment"])
			assert.EqualValues(t, -10, ranking[1].(map[string]interface{})["adjustment"])
			assert.Equal(t, "non_evaluator", ranking[1].(map[string]interface{})["adjustment_reason"])
		})
	}
}

func TestGetStoredResults_NotCalculatedYetReturns404(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)

	w := performRequest(t, http.MethodGet, s.handler.GetStoredResults,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "RESULTS_NOT_CALCULATED", jsonBody(t, w)["error"])
}

func TestGetStoredResults_RejectsWrongStage(t *testing.T) {
	for name, e := range map[string]*event.Event{"participation": newParticipationEvent(), "voting": newVotingEvent()} {
		t.Run(name, func(t *testing.T) {
			s := newTestHandlerSet()
			s.eventRepo.addEvent(e)
			// Even with a stored row (e.g. from an older recalculation), voting must not see it.
			s.resultsRepo.byEvent[e.ID.String()] = &vote.VotingResults{ID: uuid.New(), EventID: e.ID}

			w := performRequest(t, http.MethodGet, s.handler.GetStoredResults,
				gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.NotContains(t, w.Body.String(), "global_ranking")
		})
	}
}

func TestGetStoredResults_OmitsParticipantQualities(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	s.resultsRepo.byEvent[e.ID.String()] = &vote.VotingResults{
		ID:                   uuid.New(),
		EventID:              e.ID,
		ParticipantQualities: map[string]float64{uuid.NewString(): 0.42},
	}

	w := performRequest(t, http.MethodGet, s.handler.GetStoredResults,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	assert.NotContains(t, data, "participant_qualities")
}

// ---------------------------------------------------------------------------
// CalculateAndStoreResults — runs inside the transaction that moves the event into
// the results stage, so the read-only endpoint has a row to serve.
// ---------------------------------------------------------------------------

func TestCalculateAndStoreResults_StoresRankingForVisitors(t *testing.T) {
	s := newTestHandlerSet()
	e := newResultsEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	attachments := addAttachments(s, e.ID, users)
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 2,
		QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, MinEvaluationsPerFile: 1,
	}
	completed := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{attachments[1].ID, attachments[2].ID})
	completed.MarkCompleted()
	s.voteRepo.assignments[completed.ID.String()] = completed
	s.voteRepo.votes = append(s.voteRepo.votes, &vote.Vote{
		ID: uuid.New(), EventID: e.ID, AssignmentID: completed.ID, VoterID: users[0].ID,
		AttachmentID: attachments[1].ID, RankPosition: 1,
	}, &vote.Vote{
		ID: uuid.New(), EventID: e.ID, AssignmentID: completed.ID, VoterID: users[0].ID,
		AttachmentID: attachments[2].ID, RankPosition: 2,
	})

	_, calcErr := s.handler.CalculateAndStoreResults(s.handler.repositories(), e.ID.String())
	require.NoError(t, calcErr, "stage change must leave a stored ranking behind")

	stored, err := s.resultsRepo.GetByEventID(e.ID.String())
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Len(t, stored.GlobalRanking, len(attachments))
	for _, item := range stored.GlobalRanking {
		assert.NotEmpty(t, item.ParticipantName, "names must be persisted so the read-only endpoint can show authors")
	}
}

func TestCalculateAndStoreResults_RejectsVotingStage(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

	_, err := s.handler.CalculateAndStoreResults(s.handler.repositories(), e.ID.String())

	assert.Error(t, err)
	assert.Empty(t, s.resultsRepo.byEvent)
}

func TestCalculateAndStoreResults_RejectsUnknownEvent(t *testing.T) {
	s := newTestHandlerSet()

	_, err := s.handler.CalculateAndStoreResults(s.handler.repositories(), uuid.NewString())
	assert.Error(t, err)
}

// ---------------------------------------------------------------------------
// GetVotingStatistics
// ---------------------------------------------------------------------------

func TestGetVotingStatistics_ReportsCompletionRateAndNonVoters(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 2)

	completed := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{uuid.New()})
	completed.MarkCompleted()
	notCompleted := vote.NewAssignment(e.ID, users[1].ID, []uuid.UUID{uuid.New()})
	s.voteRepo.assignments[completed.ID.String()] = completed
	s.voteRepo.assignments[notCompleted.ID.String()] = notCompleted

	// Who sent their ranking is only for the event's author and the admins (VOT-10).
	w := performAs(t, http.MethodGet, s.handler.GetVotingStatistics,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil, e.AuthorID, participant.RoleParticipant)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	assert.InDelta(t, 0.5, data["completion_rate"], 1e-9)

	status := data["participant_voting_status"].(map[string]interface{})
	assert.Equal(t, true, status[users[0].ID.String()])
	assert.Equal(t, false, status[users[1].ID.String()])
}

func TestGetVotingStatistics_DoesNotReportEvaluatorQuality(t *testing.T) {
	t.Run("[VOT-10] the voting progress reports votes and completion but no quality of the evaluators", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newVotingEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 3)

		// Even with a quality stored on the assignments, the progress does not expose it (DEC-04).
		good, bad := 0.9, 0.1
		first := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{uuid.New()})
		first.MarkCompleted()
		first.QualityScore = &good
		second := vote.NewAssignment(e.ID, users[1].ID, []uuid.UUID{uuid.New()})
		second.MarkCompleted()
		second.QualityScore = &bad
		third := vote.NewAssignment(e.ID, users[2].ID, []uuid.UUID{uuid.New()})
		for _, a := range []*vote.Assignment{first, second, third} {
			s.voteRepo.assignments[a.ID.String()] = a
		}

		w := performRequest(t, http.MethodGet, s.handler.GetVotingStatistics,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]interface{})
		keys := make([]string, 0, len(data))
		for k := range data {
			keys = append(keys, k)
		}
		assert.ElementsMatch(t, []string{
			"event_id", "total_votes", "total_assignments", "completed_assignments", "completion_rate",
			"attachments_with_votes", "unique_voters", "participant_voting_status",
			"conflicts_declared", "conflicts_by_proposal",
		}, keys)
		assert.EqualValues(t, 3, data["total_assignments"])
		assert.EqualValues(t, 2, data["completed_assignments"])
		assert.NotContains(t, w.Body.String(), "quality")
	})
}

// ---------------------------------------------------------------------------
// GetVotingConfiguration / DeleteVotingConfiguration
// ---------------------------------------------------------------------------

func getConfigRequest(t *testing.T, s *testHandlerSet, eventID string) *httptest.ResponseRecorder {
	t.Helper()
	return performRequest(t, http.MethodGet, s.handler.GetVotingConfiguration,
		gin.Params{{Key: "event_id", Value: eventID}}, "", nil)
}

func TestGetVotingConfiguration_ReturnsAppliedConfiguration(t *testing.T) {
	for name, stage := range map[string]event.Stage{"voting": event.StageVoting, "results": event.StageResult} {
		t.Run(name, func(t *testing.T) {
			s := newTestHandlerSet()
			e := newVotingEvent()
			e.Stage = stage
			s.eventRepo.addEvent(e)
			cfg := vote.NewVotingConfiguration(e.ID, 2)
			s.configRepo.byEvent[e.ID.String()] = cfg

			w := getConfigRequest(t, s, e.ID.String())

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			data := jsonBody(t, w)["data"].(map[string]interface{})
			assert.Equal(t, cfg.ID.String(), data["id"])
			assert.Equal(t, e.ID.String(), data["event_id"])
			assert.EqualValues(t, 2, data["attachments_per_evaluator"])
			assert.Equal(t, "balanced", data["quality_level"], "[VOT-11]")
			assert.EqualValues(t, 0.7, data["quality_good_threshold"])
			assert.EqualValues(t, 0.45, data["quality_bad_threshold"])
			assert.EqualValues(t, 1, data["adjustment_magnitude"])
			assert.EqualValues(t, 3, data["min_evaluations_per_file"])
			createdAt, ok := data["created_at"].(string)
			assert.True(t, ok && createdAt != "")
		})
	}
}

func TestGetVotingConfiguration_WithoutLevel(t *testing.T) {
	t.Run("[VOT-11] a configuration from before #779 without a level answers it empty, with its stored thresholds", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newVotingEvent()
		s.eventRepo.addEvent(e)
		cfg := vote.NewVotingConfiguration(e.ID, 2)
		cfg.QualityLevel = nil
		cfg.QualityGoodThreshold, cfg.QualityBadThreshold = 0.6, 0.3
		s.configRepo.byEvent[e.ID.String()] = cfg

		w := getConfigRequest(t, s, e.ID.String())

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]interface{})
		assert.Contains(t, data, "quality_level")
		assert.Nil(t, data["quality_level"])
		assert.EqualValues(t, 0.6, data["quality_good_threshold"])
		assert.EqualValues(t, 0.3, data["quality_bad_threshold"])
	})
}

func TestGetVotingConfiguration_OmitsUpdatedAt(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

	w := getConfigRequest(t, s, e.ID.String())

	require.Equal(t, http.StatusOK, w.Code)
	data := jsonBody(t, w)["data"].(map[string]interface{})
	assert.Len(t, data, 12)
	assert.NotContains(t, data, "updated_at")
	assert.Equal(t, "exclusion", data["non_evaluator_sanction"])
	assert.EqualValues(t, 10, data["non_evaluator_penalty"])
}

func TestGetVotingConfiguration_ReportsTheRecommendedAdjustmentForItsProposals(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	cfg := vote.NewVotingConfiguration(e.ID, 8)
	cfg.AdjustmentMagnitude = 3
	s.configRepo.byEvent[e.ID.String()] = cfg
	for i := 0; i < 30; i++ {
		a := vote.NewAssignment(e.ID, uuid.New(), []uuid.UUID{uuid.New()})
		s.voteRepo.assignments[a.ID.String()] = a
	}

	w := getConfigRequest(t, s, e.ID.String())

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	data := jsonBody(t, w)["data"].(map[string]interface{})
	// With 30 evaluators (one assignment each) and m = 8, the recommended n is 3: the web
	// tells a recommended configuration from a custom one without computing it.
	assert.EqualValues(t, 3, data["recommended_adjustment_magnitude"])
}

func TestGetVotingConfiguration_InvalidEventID(t *testing.T) {
	s := newTestHandlerSet()

	w := getConfigRequest(t, s, "")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "MISSING_EVENT_ID", jsonBody(t, w)["code"])

	w = getConfigRequest(t, s, "not-a-uuid")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"])
}

func TestGetVotingConfiguration_NotFound(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)

	w := getConfigRequest(t, s, e.ID.String())
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "CONFIG_NOT_FOUND", jsonBody(t, w)["code"])

	s.configRepo.getErr = fmt.Errorf("lookup: %w", postgres.ErrVotingConfigurationNotFound)
	w = getConfigRequest(t, s, e.ID.String())
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "CONFIG_NOT_FOUND", jsonBody(t, w)["code"])
}

func TestGetVotingConfiguration_DatabaseFailure(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.getErr = errors.New("simulated db failure")

	w := getConfigRequest(t, s, e.ID.String())

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "CONFIG_LOOKUP_ERROR", jsonBody(t, w)["code"])
	assert.NotContains(t, w.Body.String(), "simulated db failure")
}

func TestGetVotingConfiguration_OnlyTheAuthorOrAdmin(t *testing.T) {
	s := newTestHandlerSet()
	e := newVotingEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

	serve := func(eventID string, userID uuid.UUID, role participant.Role) *httptest.ResponseRecorder {
		router := gin.New()
		router.GET("/events/:event_id/voting-config",
			func(c *gin.Context) {
				c.Set("user_id", userID.String())
				c.Set("user_role", role)
			},
			auth.RequireEventOwner(s.eventRepo),
			s.handler.GetVotingConfiguration)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events/"+eventID+"/voting-config", nil))
		return w
	}

	t.Run("author", func(t *testing.T) {
		w := serve(e.ID.String(), e.AuthorID, participant.RoleParticipant)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, e.ID.String(), jsonBody(t, w)["data"].(map[string]interface{})["event_id"])
	})
	t.Run("non-author is forbidden", func(t *testing.T) {
		w := serve(e.ID.String(), uuid.New(), participant.RoleParticipant)
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Equal(t, "FORBIDDEN", jsonBody(t, w)["error"])
	})
	t.Run("admin who is not the author", func(t *testing.T) {
		w := serve(e.ID.String(), uuid.New(), participant.RoleAdmin)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, e.ID.String(), jsonBody(t, w)["data"].(map[string]interface{})["event_id"])
	})
	t.Run("admin with unknown event gets CONFIG_NOT_FOUND", func(t *testing.T) {
		// Intentional: RequireEventOwner does not look the event up for admins.
		w := serve(uuid.NewString(), uuid.New(), participant.RoleAdmin)
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "CONFIG_NOT_FOUND", jsonBody(t, w)["code"])
	})
	t.Run("[EVE-E22] non-admin with unknown event gets EVENT_NOT_FOUND from middleware", func(t *testing.T) {
		w := serve(uuid.NewString(), uuid.New(), participant.RoleParticipant)
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "EVENT_NOT_FOUND", jsonBody(t, w)["code"])
	})
}

func TestDeleteVotingConfiguration_RejectsWhenAssignmentsExist(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)
	existingAssignment := vote.NewAssignment(e.ID, uuid.New(), []uuid.UUID{uuid.New()})
	s.voteRepo.assignments[existingAssignment.ID.String()] = existingAssignment

	w := performRequest(t, http.MethodDelete, s.handler.DeleteVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "ASSIGNMENTS_EXIST", jsonBody(t, w)["code"])
}

func TestDeleteVotingConfiguration_Success(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)

	w := performRequest(t, http.MethodDelete, s.handler.DeleteVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	_, err := s.configRepo.GetByEventID(e.ID.String())
	assert.Error(t, err, "config should have been deleted")
}

// ---------------------------------------------------------------------------
// PreviewVotingConfiguration
// ---------------------------------------------------------------------------

func previewFor(t *testing.T, inscribed, proposals int) map[string]interface{} {
	t.Helper()
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, inscribed)
	addAttachments(s, e.ID, users[:proposals])

	w := performRequest(t, http.MethodGet, s.handler.PreviewVotingConfiguration,
		gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return jsonBody(t, w)["data"].(map[string]interface{})
}

func TestPreviewVotingConfiguration_Success(t *testing.T) {
	data := previewFor(t, 4, 3)

	assert.Equal(t, float64(4), data["participants_count"])
	assert.Equal(t, float64(3), data["participants_with_proposal"])
	assert.Equal(t, true, data["can_open_voting"])
	assert.Equal(t, float64(2), data["min_m"])
	assert.Equal(t, float64(2), data["max_m"])
	assert.Equal(t, float64(2), data["recommended_m"])
	assert.Equal(t, float64(1), data["max_adjustment_magnitude"], "[VOT-01]")
	assert.Equal(t, map[string]interface{}{"2": float64(1)}, data["recommended_adjustment_by_m"], "[VOT-01]")
	assert.Equal(t, []interface{}{"flexible", "balanced", "strict"}, data["quality_levels"], "[VOT-01] the levels the author can choose")
	assert.Equal(t, map[string]interface{}{
		"quality_level":          "balanced",
		"adjustment_magnitude":   float64(1),
		"non_evaluator_sanction": "exclusion",
		"non_evaluator_penalty":  float64(10),
	}, data["defaults"], "[VOT-01]")
}

func TestPreviewVotingConfiguration_TenProposals(t *testing.T) {
	data := previewFor(t, 12, 10)

	assert.Equal(t, float64(12), data["participants_count"])
	assert.Equal(t, float64(10), data["participants_with_proposal"])
	assert.Equal(t, true, data["can_open_voting"])
	assert.Equal(t, float64(3), data["min_m"], "[VOT-01] min(3, k-1)")
	assert.Equal(t, float64(9), data["max_m"])
	assert.Equal(t, float64(8), data["recommended_m"], "[VOT-01] min(8, k-1)")
	assert.Equal(t, float64(1), data["max_adjustment_magnitude"])
	byM := data["recommended_adjustment_by_m"].(map[string]interface{})
	assert.Len(t, byM, 7, "[VOT-01] one recommended n for each accepted m, 3 to 9")
	for m := 3; m <= 9; m++ {
		assert.Equal(t, float64(1), byM[strconv.Itoa(m)], "m=%d", m)
	}
}

func TestPreviewVotingConfiguration_ReportsTheCapAndTheRecommendedAdjustmentForEachM(t *testing.T) {
	data := previewFor(t, 100, 100)

	assert.Equal(t, float64(3), data["min_m"])
	assert.Equal(t, float64(50), data["max_m"], "[VOT-01] m never exceeds 50 (VOT-E21)")
	assert.Equal(t, float64(8), data["recommended_m"])
	assert.Equal(t, float64(10), data["max_adjustment_magnitude"], "[VOT-01] max(1, floor(100/10))")
	byM := data["recommended_adjustment_by_m"].(map[string]interface{})
	assert.Len(t, byM, 48, "[VOT-01] one n for each accepted m, 3 to 50")
	assert.Equal(t, float64(10), byM["3"], "[VOT-01] k/(4·√3) = 14.4, capped at 10")
	assert.Equal(t, float64(9), byM["8"], "[VOT-01] k/(4·√8) = 8.8")
	assert.Equal(t, float64(4), byM["50"], "[VOT-01] k/(4·√50) = 3.5")
	assert.NotContains(t, byM, "51")
	defaults := data["defaults"].(map[string]interface{})
	assert.Equal(t, float64(9), defaults["adjustment_magnitude"], "[VOT-01] the default n is the recommended one for the recommended m")
	assert.Equal(t, float64(18), defaults["non_evaluator_penalty"], "[VOT-01] max(10, 2·9)")
}

func TestPreviewVotingConfiguration_TwoProposalsCannotOpen(t *testing.T) {
	data := previewFor(t, 5, 2)

	assert.Equal(t, false, data["can_open_voting"])
	assert.Equal(t, float64(1), data["min_m"])
	assert.Equal(t, float64(1), data["max_m"])
	assert.Equal(t, float64(1), data["recommended_m"])
	assert.Equal(t, map[string]interface{}{"1": float64(1)}, data["recommended_adjustment_by_m"])
}

func TestPreviewVotingConfiguration_NoProposalsClampsToZero(t *testing.T) {
	data := previewFor(t, 3, 0)

	assert.Equal(t, float64(3), data["participants_count"])
	assert.Equal(t, float64(0), data["participants_with_proposal"])
	assert.Equal(t, false, data["can_open_voting"])
	assert.Equal(t, float64(0), data["min_m"])
	assert.Equal(t, float64(0), data["max_m"])
	assert.Equal(t, float64(0), data["recommended_m"])
	assert.Equal(t, float64(1), data["max_adjustment_magnitude"])
	assert.Equal(t, map[string]interface{}{}, data["recommended_adjustment_by_m"])
}

func TestPreviewVotingConfiguration_RejectsInvalidAndUnknownEventID(t *testing.T) {
	s := newTestHandlerSet()

	w := performRequest(t, http.MethodGet, s.handler.PreviewVotingConfiguration,
		gin.Params{{Key: "event_id", Value: "not-a-uuid"}}, "", nil)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"])

	w = performRequest(t, http.MethodGet, s.handler.PreviewVotingConfiguration,
		gin.Params{{Key: "event_id", Value: uuid.NewString()}}, "", nil)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "EVENT_NOT_FOUND", jsonBody(t, w)["code"])
}

// The route is protected by RequireEventOwner: only the author (or an admin)
// reaches the handler.
func TestPreviewVotingConfiguration_OnlyTheAuthorCanSeeIt(t *testing.T) {
	s := newTestHandlerSet()
	e := newParticipationEvent()
	s.eventRepo.addEvent(e)

	serve := func(userID uuid.UUID, role participant.Role) *httptest.ResponseRecorder {
		router := gin.New()
		router.GET("/events/:event_id/voting-config/preview",
			func(c *gin.Context) {
				c.Set("user_id", userID.String())
				c.Set("user_role", role)
			},
			auth.RequireEventOwner(s.eventRepo),
			s.handler.PreviewVotingConfiguration)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events/"+e.ID.String()+"/voting-config/preview", nil))
		return w
	}

	w := serve(uuid.New(), participant.RoleParticipant)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, "FORBIDDEN", jsonBody(t, w)["error"])

	w = serve(e.AuthorID, participant.RoleParticipant)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// ---------------------------------------------------------------------------
// S-007: anonymous assignment, ranking replacement
// ---------------------------------------------------------------------------

// anonymityScenario builds event E with proposals A1 (P1), A2 (P2), A3 (P3), a participant P4
// without proposal, and the assignment X1 of P1 = [A2, A3].
type anonymityScenario struct {
	e          *event.Event
	p          []*participant.User // P1..P4
	a          []*attachment.Attachment
	assignment *vote.Assignment
}

func setupAnonymityScenario(s *testHandlerSet, e *event.Event) anonymityScenario {
	s.eventRepo.addEvent(e)
	e.Name = "Convocatoria 2026"
	users := addParticipants(s, e.ID, 4)
	mk := func(owner *participant.User, name, mime string, size int64, desc, key string) *attachment.Attachment {
		att := attachment.NewAttachment(e.ID, owner.ID, owner.ID.String()+"_file", name, key, mime, size, desc)
		s.attachmentRepo.addAttachment(att)
		return att
	}
	atts := []*attachment.Attachment{
		mk(users[0], "informe-garcia.pdf", "application/pdf", 2048, "Observación de Júpiter", "key-a1"),
		mk(users[1], "juan-perez.png", "image/png", 4096, "", "key-a2"),
		mk(users[2], "notas.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 8192, "Notas de campo", "key-a3"),
	}
	assignment := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{atts[1].ID, atts[2].ID})
	s.voteRepo.assignments[assignment.ID.String()] = assignment
	s.configRepo.byEvent[e.ID.String()] = vote.NewVotingConfiguration(e.ID, 2)
	return anonymityScenario{e: e, p: users, a: atts, assignment: assignment}
}

func assignmentParams(e *event.Event, p *participant.User) gin.Params {
	return gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}
}

func TestGetParticipantAssignment_ReturnsAnonymousPayload(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[0]), "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "Convocatoria 2026", resp["event_name"])
	assert.Equal(t, sc.p[0].ID.String(), resp["participant_id"])

	a := resp["assignment"].(map[string]interface{})
	assert.ElementsMatch(t, []string{"id", "event_id", "is_completed", "completed_at", "attachments", "conflicts_declared", "conflict_limit"}, keys(a))
	assert.EqualValues(t, 0, a["conflicts_declared"], "VOT-06: how many conflicts the evaluator declared")
	assert.EqualValues(t, 1, a["conflict_limit"], "VOT-06: and how many they may declare, max(1, ⌊2/4⌋)")
	assert.Equal(t, sc.assignment.ID.String(), a["id"])
	assert.Equal(t, false, a["is_completed"])
	assert.Nil(t, a["completed_at"])

	items := a["attachments"].([]interface{})
	require.Len(t, items, 2)
	first := items[0].(map[string]interface{})
	second := items[1].(map[string]interface{})
	for _, it := range items {
		assert.ElementsMatch(t, []string{"id", "label", "mime_type", "file_size", "description"}, keys(it.(map[string]interface{})))
	}
	assert.Equal(t, sc.a[1].ID.String(), first["id"])
	assert.Equal(t, "Propuesta 1", first["label"])
	assert.Equal(t, "image/png", first["mime_type"])
	assert.Equal(t, float64(4096), first["file_size"])
	assert.Nil(t, first["description"])
	assert.Equal(t, "Propuesta 2", second["label"])
	assert.Equal(t, "Notas de campo", second["description"])

	body := w.Body.String()
	for _, leaked := range []string{
		"juan-perez.png", "notas.docx", sc.p[1].ID.String(), sc.p[2].ID.String(),
		"original_name", "filename", "file_path", "attachment_ids", "quality_score",
		"expertise_match_score", "conflict_of_interest", "vote_count",
	} {
		assert.NotContains(t, body, leaked)
	}
}

func keys(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestGetParticipantAssignment_AvailableInResults(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newResultsEvent())
	completedAt := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	sc.assignment.IsCompleted = true
	sc.assignment.CompletedAt = &completedAt

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[0]), "", nil)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	a := jsonBody(t, w)["assignment"].(map[string]interface{})
	assert.Equal(t, true, a["is_completed"])
	assert.Equal(t, "2026-10-10T12:00:00Z", a["completed_at"])
	assert.Len(t, a["attachments"], 2)
}

func TestGetParticipantAssignment_NoAssignment(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[3]), "", nil)

	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "NO_ASSIGNMENT", resp["code"])
	assert.Equal(t, "Participant has no assignment in this event", resp["error"])
}

func TestGetParticipantAssignment_DatabaseErrorIsNotNoAssignment(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	s.voteRepo.getAssignmentByPartErr = errors.New("db down")

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[0]), "", nil)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "RETRIEVAL_ERROR", jsonBody(t, w)["code"])
}

func TestGetParticipantAssignment_AssignedAttachmentMissingFromEvent(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	sc.assignment.AttachmentIDs = append(sc.assignment.AttachmentIDs, uuid.NewString())

	w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[0]), "", nil)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "RETRIEVAL_ERROR", jsonBody(t, w)["code"])
}

func submitBody(assignment *vote.Assignment, ranks ...[2]interface{}) map[string]interface{} {
	rankings := make([]map[string]interface{}, len(ranks))
	for i, r := range ranks {
		rankings[i] = map[string]interface{}{"attachment_id": r[0].(uuid.UUID).String(), "rank": r[1]}
	}
	return map[string]interface{}{"assignment_id": assignment.ID.String(), "rankings": rankings}
}

func votesOf(s *testHandlerSet, assignmentID uuid.UUID) map[uuid.UUID]int {
	out := map[uuid.UUID]int{}
	for _, v := range s.voteRepo.votes {
		if v.AssignmentID == assignmentID {
			out[v.AttachmentID] = v.RankPosition
		}
	}
	return out
}

func TestSubmitRankingVotes_FirstSubmissionIsNotAReplacement(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1}, [2]interface{}{sc.a[2].ID, 2})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, "Ranking votes submitted successfully", resp["message"])
	assert.Equal(t, sc.e.ID.String(), resp["event_id"])
	assert.Equal(t, sc.p[0].ID.String(), resp["participant_id"])
	assert.Equal(t, float64(2), resp["votes_count"])
	assert.Equal(t, false, resp["replaced"])

	require.Len(t, s.voteRepo.replaceCalls, 1)
	call := s.voteRepo.replaceCalls[0]
	assert.Equal(t, sc.assignment.ID.String(), call.assignmentID)
	require.Len(t, call.votes, 2)
	for _, v := range call.votes {
		assert.Equal(t, sc.assignment.ID, v.AssignmentID)
		assert.Equal(t, sc.p[0].ID, v.VoterID)
		assert.Equal(t, sc.e.ID, v.EventID)
	}
}

func TestSubmitRankingVotes_ReplacesCompletedRanking(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	for i, att := range sc.a[1:] {
		v := vote.NewVote(sc.e.ID, sc.p[0].ID, att.ID, i+1)
		v.AssignmentID = sc.assignment.ID
		s.voteRepo.votes = append(s.voteRepo.votes, v)
	}
	sc.assignment.MarkCompleted()
	body := submitBody(sc.assignment, [2]interface{}{sc.a[2].ID, 1}, [2]interface{}{sc.a[1].ID, 2})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	resp := jsonBody(t, w)
	assert.Equal(t, true, resp["replaced"])
	assert.Equal(t, float64(2), resp["votes_count"])
	assert.Equal(t, map[uuid.UUID]int{sc.a[2].ID: 1, sc.a[1].ID: 2}, votesOf(s, sc.assignment.ID))
	assert.True(t, sc.assignment.IsCompleted)
}

func TestSubmitRankingVotes_ReplacesAfterPartialSubmission(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	prev := vote.NewVote(sc.e.ID, sc.p[0].ID, sc.a[1].ID, 1)
	prev.AssignmentID = sc.assignment.ID
	s.voteRepo.votes = append(s.voteRepo.votes, prev)
	body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1}, [2]interface{}{sc.a[2].ID, 2})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, true, jsonBody(t, w)["replaced"])
	assert.Len(t, votesOf(s, sc.assignment.ID), 2, "no duplicated vote for the first proposal")
}

func TestSubmitRankingVotes_RejectsOutsideVoting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		e     *event.Event
		stage string
	}{
		{"results", newResultsEvent(), "results"},
		{"participation", newParticipationEvent(), "participation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestHandlerSet()
			sc := setupAnonymityScenario(s, tc.e)
			body := submitBody(sc.assignment, [2]interface{}{sc.a[2].ID, 1}, [2]interface{}{sc.a[1].ID, 2})

			w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			assert.Equal(t, "Voting is only allowed during voting stage", resp["error"])
			assert.Equal(t, tc.stage, resp["current_stage"])
			assert.Empty(t, s.voteRepo.replaceCalls)
			assert.Empty(t, s.voteRepo.votes)
		})
	}
}

func TestSubmitRankingVotes_ReturnsErrorWhenSaveFails(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	s.voteRepo.replaceVotesErr = errors.New("insert vote")
	body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1}, [2]interface{}{sc.a[2].ID, 2})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, "Failed to save votes", jsonBody(t, w)["error"])
	assert.Empty(t, s.voteRepo.votes)
}

// The event was in voting when the handler read it, but the author published the results before
// the ranking was stored: the repository finds it in results once it holds the event row.
func TestSubmitRankingVotes_RefusedWhenPublishedWhileStoring(t *testing.T) {
	t.Run("[GAR-23][VOT-E10] a ranking the repository refuses because the event moved to results answers 400 with the current stage and notifies nobody", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.voteRepo.replaceVotesErr = &postgres.NotInVotingError{Stage: event.StageResult}
		body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1}, [2]interface{}{sc.a[2].ID, 2})

		w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "Voting is only allowed during voting stage", resp["error"])
		assert.Equal(t, "results", resp["current_stage"])
		assert.Empty(t, s.voteRepo.votes)
		assert.Empty(t, s.notifRepo.created, "no «ranking sent» notice for a refused ranking")
	})
}

func TestSubmitRankingVotes_RejectsUnassignedAttachment(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	body := submitBody(sc.assignment, [2]interface{}{sc.a[0].ID, 1}, [2]interface{}{sc.a[1].ID, 2})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", body)

	require.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "Attachment is not assigned to this participant: "+sc.a[0].ID.String(), jsonBody(t, w)["error"])
	assert.Empty(t, s.voteRepo.replaceCalls)
}

func TestSubmitRankingVotes_RejectsMalformedPathIDs(t *testing.T) {
	s := newTestHandlerSet()
	sc := setupAnonymityScenario(s, newVotingEvent())
	body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1})

	w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes,
		gin.Params{{Key: "event_id", Value: sc.e.ID.String()}, {Key: "participant_id", Value: "not-a-uuid"}}, "", body)

	assert.Contains(t, []int{http.StatusBadRequest, http.StatusForbidden}, w.Code, "must not panic")
}

// The event id of the participant's own operations is checked before the event is looked up: a
// missing or malformed one answers 400 INVALID_EVENT_ID, never 404 or a 400 without a code (EVE-E21).
func TestParticipantOperations_RejectMissingOrMalformedEventID(t *testing.T) {
	t.Run("[EVE-E21][VOT-E14] viewing the assignment and sending the ranking with a missing or malformed event id answer 400 INVALID_EVENT_ID", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		body := submitBody(sc.assignment, [2]interface{}{sc.a[1].ID, 1})
		for _, id := range []string{"", "not-a-uuid"} {
			params := gin.Params{{Key: "event_id", Value: id}, {Key: "participant_id", Value: sc.p[0].ID.String()}}

			w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, params, "", nil)
			assert.Equal(t, http.StatusBadRequest, w.Code, "assignment, event id %q", id)
			assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"], "assignment, event id %q", id)

			w = performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, params, "", body)
			assert.Equal(t, http.StatusBadRequest, w.Code, "ranking, event id %q", id)
			assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"], "ranking, event id %q", id)
		}
		assert.Empty(t, s.voteRepo.replaceCalls)
	})
}
