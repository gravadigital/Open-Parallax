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
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
)

// participantsRoute mounts the participants list as main does: behind RequireEventOwner, with the
// caller left in the context as the JWT middleware leaves it.
func participantsRoute(s *testEventHandlerSet, userID uuid.UUID, role participant.Role) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/events/:event_id/participants", func(c *gin.Context) {
		c.Set("user_id", userID.String())
		c.Set("user_role", role)
	}, auth.RequireEventOwner(s.eventRepo), s.handler.GetEventParticipants)
	return r
}

func listParticipants(r *gin.Engine, eventID uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events/"+eventID.String()+"/participants", nil))
	return w
}

func TestListEventParticipants(t *testing.T) {
	setUp := func() (*testEventHandlerSet, *event.Event, uuid.UUID, *participant.User) {
		s := newTestEventHandlerSet()
		e, authorID := newRegisterableEvent()
		s.eventRepo.addEvent(e)
		luz := verifiedParticipant(s.userRepo, "Luz", "luz@example.com")
		luz.CreatedAt = time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
		joined := time.Date(2026, 10, 2, 15, 30, 0, 0, time.UTC)
		s.userRepo.setEventParticipants(e.ID.String(), []*participant.UserWithEventRole{{User: *luz, EventRole: "participant", JoinedAt: joined}})
		return s, e, authorID, luz
	}

	t.Run("[INS-04] the author lists the registered participants with id, name, email, role, the date they registered in the event and the account's creation date", func(t *testing.T) {
		s, e, authorID, luz := setUp()
		w := listParticipants(participantsRoute(s, authorID, participant.RoleParticipant), e.ID)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		list := jsonBody(t, w)["data"].(map[string]interface{})["participants"].([]interface{})
		require.Len(t, list, 1)
		p := list[0].(map[string]interface{})
		assert.Equal(t, luz.ID.String(), p["id"])
		assert.Equal(t, "Luz", p["name"])
		assert.Equal(t, "luz@example.com", p["email"])
		assert.Equal(t, "participant", p["role"])
		assert.Equal(t, "2026-10-02T15:30:00Z", p["registered_at"])
		assert.Equal(t, "2026-09-01T10:00:00Z", p["created_at"])
	})

	t.Run("[INS-04] an administrator lists them too, also in an event in creation", func(t *testing.T) {
		s, e, _, _ := setUp()
		e.Stage = event.StageCreation
		w := listParticipants(participantsRoute(s, uuid.New(), participant.RoleAdmin), e.ID)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), "luz@example.com")
	})

	t.Run("[INS-E23] anyone else, a registered participant included, gets 403 FORBIDDEN without the emails", func(t *testing.T) {
		s, e, _, luz := setUp()
		for _, caller := range []struct {
			id   uuid.UUID
			role participant.Role
		}{{luz.ID, participant.RoleParticipant}, {uuid.New(), participant.RoleParticipant}, {uuid.New(), legacyOrganizer}} {
			w := listParticipants(participantsRoute(s, caller.id, caller.role), e.ID)
			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Equal(t, "FORBIDDEN", jsonBody(t, w)["error"])
			assert.NotContains(t, w.Body.String(), "luz@example.com")
		}
	})
}

func TestUnverifiedParticipantKeepsTakingPart(t *testing.T) {
	t.Run("[639-AC-02] a participant registered before, without the email verified, still uploads the proposal", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		e, _ := newParticipationStageEvent()
		s.eventRepo.addEvent(e)
		p := participant.NewParticipant("P", "One", "p@example.com")
		require.False(t, p.IsEmailVerified())
		s.userRepo.addUser(p)
		s.eventRepo.byParticipant[p.ID.String()] = []*event.Event{e}

		w, c := buildMultipartUpload(t,
			gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}},
			"photo.jpg", "image/jpeg", jpegContent)
		s.handler.UploadAttachment(c)
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	})

	t.Run("[639-AC-02] and sends the ranking of the voting", func(t *testing.T) {
		s := newTestHandlerSet()
		e, p, assignment, attachments := setupVotingScenario(t, s)
		require.False(t, p.IsEmailVerified())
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
	})
}
