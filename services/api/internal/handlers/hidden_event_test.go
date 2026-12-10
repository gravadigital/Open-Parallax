package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// An event in creation exists only for its author and the admins: to anyone else every operation
// answers exactly what it answers for an event that does not exist, before looking at the
// permission or the stage (EVE-E22, DEC-26).

func participantParams(eventID string, participantID uuid.UUID) gin.Params {
	return gin.Params{{Key: "event_id", Value: eventID}, {Key: "participant_id", Value: participantID.String()}}
}

// assertSameAsMissing checks that a hidden event and a missing one get the very same answer.
func assertSameAsMissing(t *testing.T, hidden, missing *httptest.ResponseRecorder) {
	t.Helper()
	assert.Equal(t, http.StatusNotFound, hidden.Code, hidden.Body.String())
	assert.Equal(t, missing.Code, hidden.Code)
	assert.JSONEq(t, `{"error":"Event not found","code":"EVENT_NOT_FOUND"}`, hidden.Body.String())
	assert.Equal(t, missing.Body.String(), hidden.Body.String(), "a hidden event must answer byte for byte like a missing one")
}

func TestUploadAttachment_HiddenEventLooksMissing(t *testing.T) {
	t.Run("[EVE-E22][INS-E7] uploading to another's event in creation answers like a missing event, not with its stage", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		author := uuid.New()
		draft := newDraftEvent(author)
		s.eventRepo.addEvent(draft)
		luz := uuid.New()

		hidden := performAs(t, http.MethodPost, s.handler.UploadAttachment, participantParams(draft.ID.String(), luz), "", nil, luz, participant.RoleParticipant)
		missing := performAs(t, http.MethodPost, s.handler.UploadAttachment, participantParams(uuid.NewString(), luz), "", nil, luz, participant.RoleParticipant)
		assertSameAsMissing(t, hidden, missing)
	})

	t.Run("[INS-E7] outside participation a visible event answers with its stage", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		voting := newVotingEvent()
		s.eventRepo.addEvent(voting)
		luz := uuid.New()

		w := performAs(t, http.MethodPost, s.handler.UploadAttachment, participantParams(voting.ID.String(), luz), "", nil, luz, participant.RoleParticipant)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_EVENT_STAGE", body["code"])
		assert.Equal(t, "voting", body["current_stage"])
	})

	t.Run("[INS-E7] the author of an event in creation sees it, so the stage rule answers", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		author := uuid.New()
		draft := newDraftEvent(author)
		s.eventRepo.addEvent(draft)

		w := performAs(t, http.MethodPost, s.handler.UploadAttachment, participantParams(draft.ID.String(), author), "", nil, author, participant.RoleParticipant)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_EVENT_STAGE", jsonBody(t, w)["code"])
	})
}

func TestGetParticipantAssignment_HiddenEventLooksMissing(t *testing.T) {
	t.Run("[EVE-E22][VOT-E7] asking for the assignment of another's event in creation answers like a missing event, not with its stage", func(t *testing.T) {
		s := newTestHandlerSet()
		draft := newDraftEvent(uuid.New())
		s.eventRepo.addEvent(draft)
		luz := uuid.New()

		hidden := performAs(t, http.MethodGet, s.handler.GetParticipantAssignment, participantParams(draft.ID.String(), luz), "", nil, luz, participant.RoleParticipant)
		missing := performAs(t, http.MethodGet, s.handler.GetParticipantAssignment, participantParams(uuid.NewString(), luz), "", nil, luz, participant.RoleParticipant)
		assertSameAsMissing(t, hidden, missing)
	})

	t.Run("[VOT-E7] outside voting and results a visible event answers with its stage", func(t *testing.T) {
		s := newTestHandlerSet()
		open := newParticipationEvent()
		s.eventRepo.addEvent(open)
		luz := uuid.New()

		w := performAs(t, http.MethodGet, s.handler.GetParticipantAssignment, participantParams(open.ID.String(), luz), "", nil, luz, participant.RoleParticipant)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "participation", jsonBody(t, w)["current_stage"])
	})
}

func rankingBody() map[string]interface{} {
	return map[string]interface{}{
		"assignment_id": uuid.NewString(),
		"rankings":      []map[string]interface{}{{"attachment_id": uuid.NewString(), "rank": 1}},
	}
}

func TestSubmitRankingVotes_HiddenEventLooksMissing(t *testing.T) {
	t.Run("[EVE-E22][VOT-E10] sending a ranking to another's event in creation answers like a missing event, not with its stage", func(t *testing.T) {
		s := newTestHandlerSet()
		draft := newDraftEvent(uuid.New())
		s.eventRepo.addEvent(draft)
		luz := uuid.New()

		hidden := performAs(t, http.MethodPost, s.handler.SubmitRankingVotes, participantParams(draft.ID.String(), luz), "", rankingBody(), luz, participant.RoleParticipant)
		missing := performAs(t, http.MethodPost, s.handler.SubmitRankingVotes, participantParams(uuid.NewString(), luz), "", rankingBody(), luz, participant.RoleParticipant)
		assertSameAsMissing(t, hidden, missing)
	})

	t.Run("[VOT-E10] outside voting a visible event answers with its stage", func(t *testing.T) {
		s := newTestHandlerSet()
		open := newParticipationEvent()
		s.eventRepo.addEvent(open)
		luz := uuid.New()

		w := performAs(t, http.MethodPost, s.handler.SubmitRankingVotes, participantParams(open.ID.String(), luz), "", rankingBody(), luz, participant.RoleParticipant)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "Voting is only allowed during voting stage", body["error"])
		assert.Equal(t, "participation", body["current_stage"])
	})
}

func TestGetStoredResults_HiddenEventLooksMissing(t *testing.T) {
	t.Run("[EVE-E22][RES-E1] the results of another's event in creation answer like a missing event, not with its stage", func(t *testing.T) {
		s := newTestHandlerSet()
		author := uuid.New()
		draft := newDraftEvent(author)
		s.eventRepo.addEvent(draft)

		for who, caller := range map[string]uuid.UUID{"anonymous": uuid.Nil, "another user": uuid.New()} {
			hidden := performAs(t, http.MethodGet, s.handler.GetStoredResults, eventParams(draft), "", nil, caller, participant.RoleParticipant)
			missing := performAs(t, http.MethodGet, s.handler.GetStoredResults, eventParams(&event.Event{ID: uuid.New()}), "", nil, caller, participant.RoleParticipant)
			t.Log(who)
			assertSameAsMissing(t, hidden, missing)
		}
	})

	t.Run("[RES-E1] a visible event outside results, and the author's own event in creation, answer 403 with the stage", func(t *testing.T) {
		s := newTestHandlerSet()
		open := newParticipationEvent()
		s.eventRepo.addEvent(open)
		author := uuid.New()
		draft := newDraftEvent(author)
		s.eventRepo.addEvent(draft)

		w := performAs(t, http.MethodGet, s.handler.GetStoredResults, eventParams(open), "", nil, uuid.Nil, "")
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "participation", jsonBody(t, w)["current_stage"])

		w = performAs(t, http.MethodGet, s.handler.GetStoredResults, eventParams(draft), "", nil, author, participant.RoleParticipant)
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "creation", jsonBody(t, w)["current_stage"])
	})
}

func TestGetVotingStatistics_MissingEvent(t *testing.T) {
	t.Run("[VOT-10][EVE-E22] the voting progress of a missing event answers 404, exactly like a hidden one", func(t *testing.T) {
		s := newTestHandlerSet()
		draft := newDraftEvent(uuid.New())
		s.eventRepo.addEvent(draft)

		hidden := performAs(t, http.MethodGet, s.handler.GetVotingStatistics, eventParams(draft), "", nil, uuid.Nil, "")
		missing := performAs(t, http.MethodGet, s.handler.GetVotingStatistics, eventParams(&event.Event{ID: uuid.New()}), "", nil, uuid.Nil, "")
		assert.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())
		assertSameAsMissing(t, hidden, missing)
	})

	t.Run("[VOT-E20][EVE-E21] a malformed event id is refused as such, not as an internal failure", func(t *testing.T) {
		s := newTestHandlerSet()
		w := performAs(t, http.MethodGet, s.handler.GetVotingStatistics, gin.Params{{Key: "event_id", Value: "not-a-uuid"}}, "", nil, uuid.Nil, "")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"])
	})
}

func TestGetEventAttachments_MissingEvent(t *testing.T) {
	t.Run("[INS-08][EVE-E22] the proposals of a missing event answer 404, exactly like a hidden one", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		draft := newDraftEvent(uuid.New())
		s.eventRepo.addEvent(draft)
		luz := uuid.New()

		hidden := performAs(t, http.MethodGet, s.handler.GetEventAttachments, eventParams(draft), "", nil, luz, participant.RoleParticipant)
		missing := performAs(t, http.MethodGet, s.handler.GetEventAttachments, eventParams(&event.Event{ID: uuid.New()}), "", nil, luz, participant.RoleParticipant)
		assert.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())
		assertSameAsMissing(t, hidden, missing)
	})

	t.Run("[INS-08][EVE-E21] a malformed event id is refused as such", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		w := performAs(t, http.MethodGet, s.handler.GetEventAttachments, gin.Params{{Key: "event_id", Value: "not-a-uuid"}}, "", nil, uuid.New(), participant.RoleParticipant)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_EVENT_ID", jsonBody(t, w)["code"])
	})
}

func TestCreateEvent_NameOfHiddenEventStaysTaken(t *testing.T) {
	t.Run("[EVE-04][EVE-E7] creating an event with the name of another's event in creation is refused: names stay unique", func(t *testing.T) {
		s := newTestEventHandlerSet()
		other := participant.NewParticipant("Ana", "Author", "author@example.com")
		s.userRepo.addUser(other)
		hidden := event.NewEvent("Noche de cometas", "desc", other.ID, time.Now(), time.Now().AddDate(0, 0, 1), "org")
		require.Equal(t, event.StageCreation, hidden.Stage)
		s.eventRepo.addEvent(hidden)

		luz := participant.NewParticipant("Luz", "Pérez", "luz@example.com")
		s.userRepo.addUser(luz)
		body := map[string]interface{}{
			"name":        "Noche de cometas",
			"description": "Una noche mirando cometas.",
			"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
			"end_date":    dateStr(time.Now().AddDate(0, 0, 6)),
		}
		w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, luz.ID.String(), body)
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "DUPLICATE_EVENT_NAME", jsonBody(t, w)["code"])
	})
}
