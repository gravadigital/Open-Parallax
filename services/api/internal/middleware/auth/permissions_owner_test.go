package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// legacyOrganizer is the global role organizer that sessions issued before #642 still carry:
// the role no longer exists, but such a token stays valid until it expires (DEC-21).
const legacyOrganizer = participant.Role("organizer")

// oneEvent is an EventRepository that knows a single event; any other id is not found.
type oneEvent struct {
	postgres.EventRepository
	evt *event.Event
}

func (r oneEvent) GetByID(id string) (*event.Event, error) {
	if r.evt != nil && r.evt.ID.String() == id {
		return r.evt, nil
	}
	return nil, errors.New("record not found")
}

// ownerRouter mounts the three operations that only the author or an admin may perform
// (configure the voting, generate assignments, recalculate the results) behind the same
// middlewares as main does, each answering 200 when the request gets through.
func ownerRouter(evt *event.Event) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	g := r.Group("/events", JWTAuthMiddleware())
	g.POST("/:event_id/voting-config", RequireEventOwner(oneEvent{evt: evt}), ok)
	g.POST("/:event_id/generate-assignments", RequireEventOwner(oneEvent{evt: evt}), ok)
	g.POST("/:event_id/distributed-results/recalculate", RequireEventOwner(oneEvent{evt: evt}), ok)
	return r
}

var ownerOnlyOperations = []string{"voting-config", "generate-assignments", "distributed-results/recalculate"}

func postAs(t *testing.T, r *gin.Engine, eventID, operation string, caller uuid.UUID, role participant.Role) (int, map[string]any) {
	t.Helper()
	token, err := GenerateToken(caller, "caller@example.com", role)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/events/"+eventID+"/"+operation, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]any
	if w.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body
}

func TestRequireEventOwner_OwnerOnlyOperations(t *testing.T) {
	evt := &event.Event{ID: uuid.New(), AuthorID: uuid.New()}
	r := ownerRouter(evt)

	t.Run("[VOT-12][RES-06] the author and an admin configure, generate assignments and recalculate", func(t *testing.T) {
		for _, op := range ownerOnlyOperations {
			status, _ := postAs(t, r, evt.ID.String(), op, evt.AuthorID, participant.RoleParticipant)
			assert.Equal(t, http.StatusOK, status, "author, %s", op)
			status, _ = postAs(t, r, evt.ID.String(), op, uuid.New(), participant.RoleAdmin)
			assert.Equal(t, http.StatusOK, status, "admin, %s", op)
		}
	})

	t.Run("[VOT-E19] someone who is neither the author nor an admin is refused with 403 FORBIDDEN", func(t *testing.T) {
		for _, op := range ownerOnlyOperations {
			status, body := postAs(t, r, evt.ID.String(), op, uuid.New(), participant.RoleParticipant)
			assert.Equal(t, http.StatusForbidden, status, op)
			assert.Equal(t, "FORBIDDEN", body["error"], op)
			assert.NotEmpty(t, body["message"], op)
		}
	})

	t.Run("[642-AC-02] a session issued with the organizer role is refused on another's event and gets through on its own", func(t *testing.T) {
		for _, op := range ownerOnlyOperations {
			status, body := postAs(t, r, evt.ID.String(), op, uuid.New(), legacyOrganizer)
			assert.Equal(t, http.StatusForbidden, status, "another's event, %s", op)
			assert.Equal(t, "FORBIDDEN", body["error"], "another's event, %s", op)

			status, _ = postAs(t, r, evt.ID.String(), op, evt.AuthorID, legacyOrganizer)
			assert.Equal(t, http.StatusOK, status, "own event, %s", op)
		}
	})
}

// postRaw is postAs keeping the raw body, to compare two answers byte for byte.
func postRaw(t *testing.T, r *gin.Engine, eventID, operation string, caller uuid.UUID, role participant.Role) (int, string) {
	t.Helper()
	token, err := GenerateToken(caller, "caller@example.com", role)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/events/"+eventID+"/"+operation, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestRequireEventOwner_HiddenEventLooksMissing(t *testing.T) {
	author := uuid.New()
	hidden := &event.Event{ID: uuid.New(), AuthorID: author, Stage: event.StageCreation}
	r := ownerRouter(hidden)

	t.Run("[EVE-E22][DEC-26] someone who is neither the author nor an admin gets for another's event in creation exactly what a missing event answers", func(t *testing.T) {
		for _, op := range ownerOnlyOperations {
			stranger := uuid.New()
			status, body := postRaw(t, r, hidden.ID.String(), op, stranger, participant.RoleParticipant)
			missingStatus, missingBody := postRaw(t, r, uuid.NewString(), op, stranger, participant.RoleParticipant)
			assert.Equal(t, http.StatusNotFound, status, op)
			assert.JSONEq(t, `{"error":"Event not found","code":"EVENT_NOT_FOUND"}`, body, op)
			assert.Equal(t, missingStatus, status, op)
			assert.Equal(t, missingBody, body, "%s: a hidden event must answer like a missing one", op)

			status, body = postRaw(t, r, hidden.ID.String(), op, stranger, legacyOrganizer)
			assert.Equal(t, missingBody, body, "%s: an organizer session gets the same 404 (status %d)", op, status)
		}
	})

	t.Run("[EVE-E22] the author and an admin see it and get through", func(t *testing.T) {
		for _, op := range ownerOnlyOperations {
			status, _ := postAs(t, r, hidden.ID.String(), op, author, participant.RoleParticipant)
			assert.Equal(t, http.StatusOK, status, "author, %s", op)
			status, _ = postAs(t, r, hidden.ID.String(), op, uuid.New(), participant.RoleAdmin)
			assert.Equal(t, http.StatusOK, status, "admin, %s", op)
		}
	})

	t.Run("[EVE-E20] on an event that can be seen, someone who is not the author is refused with 403", func(t *testing.T) {
		for _, stage := range []event.Stage{event.StageParticipation, event.StageVoting, event.StageResult} {
			visible := &event.Event{ID: uuid.New(), AuthorID: author, Stage: stage}
			vr := ownerRouter(visible)
			for _, op := range ownerOnlyOperations {
				status, body := postAs(t, vr, visible.ID.String(), op, uuid.New(), participant.RoleParticipant)
				assert.Equal(t, http.StatusForbidden, status, "%s in %s", op, stage)
				assert.Equal(t, "FORBIDDEN", body["error"], "%s in %s", op, stage)
			}
		}
	})
}

// participantRouter mounts the operations a participant makes on their own behalf as main does:
// the identifiers' format first (EVE-E21), then the event is looked up (EVE-E22), then
// RequireSelfParticipant (INS-E18), then the handler. The vote draft does the same without
// looking the event up.
func participantRouter(evt *event.Event) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	g := r.Group("/events", JWTAuthMiddleware())
	g.POST("/:event_id/participants/:participant_id/attachment", RequireWellFormedIDs(), RequireVisibleEvent(oneEvent{evt: evt}), RequireSelfParticipant(), ok)
	g.POST("/:event_id/participants/:participant_id/vote-draft", RequireWellFormedIDs(), RequireSelfParticipant(), ok)
	return r
}

func TestRequireVisibleEvent_BeforeThePermission(t *testing.T) {
	author := uuid.New()
	hidden := &event.Event{ID: uuid.New(), AuthorID: author, Stage: event.StageCreation}
	visible := &event.Event{ID: uuid.New(), AuthorID: author, Stage: event.StageParticipation}
	someoneElse := uuid.NewString()

	t.Run("[EVE-E22] acting for another participant on a missing or hidden event answers 404 EVENT_NOT_FOUND before the INS-E18 permission", func(t *testing.T) {
		caller := uuid.New()
		hiddenStatus, hiddenBody := postRaw(t, participantRouter(hidden), hidden.ID.String(), "participants/"+someoneElse+"/attachment", caller, participant.RoleParticipant)
		missingStatus, missingBody := postRaw(t, participantRouter(hidden), uuid.NewString(), "participants/"+someoneElse+"/attachment", caller, participant.RoleParticipant)
		assert.Equal(t, http.StatusNotFound, hiddenStatus)
		assert.JSONEq(t, `{"error":"Event not found","code":"EVENT_NOT_FOUND"}`, hiddenBody)
		assert.Equal(t, missingStatus, hiddenStatus)
		assert.Equal(t, missingBody, hiddenBody)
	})

	t.Run("[INS-E18] on an event that can be seen, acting for another participant is refused with 403", func(t *testing.T) {
		status, body := postAs(t, participantRouter(visible), visible.ID.String(), "participants/"+someoneElse+"/attachment", uuid.New(), participant.RoleAdmin)
		assert.Equal(t, http.StatusForbidden, status)
		assert.Equal(t, "FORBIDDEN", body["error"])
	})

	t.Run("[EVE-E22] the author and an admin see an event in creation; the participant gets through on their own behalf", func(t *testing.T) {
		status, _ := postAs(t, participantRouter(hidden), hidden.ID.String(), "participants/"+author.String()+"/attachment", author, participant.RoleParticipant)
		assert.Equal(t, http.StatusOK, status)
		admin := uuid.New()
		status, _ = postAs(t, participantRouter(hidden), hidden.ID.String(), "participants/"+admin.String()+"/attachment", admin, participant.RoleAdmin)
		assert.Equal(t, http.StatusOK, status)
		caller := uuid.New()
		status, _ = postAs(t, participantRouter(visible), visible.ID.String(), "participants/"+caller.String()+"/attachment", caller, participant.RoleParticipant)
		assert.Equal(t, http.StatusOK, status)
	})

}

func TestRequireWellFormedIDs_BeforeTheEventAndThePermission(t *testing.T) {
	author := uuid.New()
	hidden := &event.Event{ID: uuid.New(), AuthorID: author, Stage: event.StageCreation}

	t.Run("[EVE-E21] a missing or malformed event id answers 400 INVALID_EVENT_ID before the event is looked up and before the permission, to anyone", func(t *testing.T) {
		caller := uuid.New()
		for _, op := range []string{"attachment", "vote-draft"} {
			for _, id := range []string{"not-a-uuid", ""} {
				for _, target := range []string{caller.String(), uuid.NewString()} {
					for _, role := range []participant.Role{participant.RoleParticipant, participant.RoleAdmin} {
						status, body := postRaw(t, participantRouter(hidden), id, "participants/"+target+"/"+op, caller, role)
						assert.Equal(t, http.StatusBadRequest, status, "%s, event id %q, role %s", op, id, role)
						assert.JSONEq(t, `{"error":"Invalid event ID format","code":"INVALID_EVENT_ID"}`, body, "%s, event id %q, role %s", op, id, role)
					}
				}
			}
		}
	})

	t.Run("[EVE-E21][INS-E18] a malformed participant id answers 400 BAD_REQUEST before a missing or hidden event is looked up", func(t *testing.T) {
		for _, eventID := range []string{hidden.ID.String(), uuid.NewString()} {
			for _, id := range []string{"not-a-uuid", ""} {
				status, body := postAs(t, participantRouter(hidden), eventID, "participants/"+id+"/attachment", uuid.New(), participant.RoleParticipant)
				assert.Equal(t, http.StatusBadRequest, status, "participant id %q", id)
				assert.Equal(t, "BAD_REQUEST", body["error"], "participant id %q", id)
				assert.NotEmpty(t, body["message"], "participant id %q", id)
			}
		}
	})

	t.Run("[EVE-E22] a well-formed id of a missing or hidden event still answers 404 EVENT_NOT_FOUND", func(t *testing.T) {
		caller := uuid.New()
		for _, eventID := range []string{hidden.ID.String(), uuid.NewString()} {
			status, body := postRaw(t, participantRouter(hidden), eventID, "participants/"+caller.String()+"/attachment", caller, participant.RoleParticipant)
			assert.Equal(t, http.StatusNotFound, status)
			assert.JSONEq(t, `{"error":"Event not found","code":"EVENT_NOT_FOUND"}`, body)
		}
	})
}
