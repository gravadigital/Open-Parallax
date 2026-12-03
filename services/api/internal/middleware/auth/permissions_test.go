package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// selfOnlyRouter mounts RequireSelfParticipant the way main does, on a route that answers 200
// when the request gets through.
func selfOnlyRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/events/:event_id/participants/:participant_id/resource",
		JWTAuthMiddleware(), RequireSelfParticipant(),
		func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func callAs(t *testing.T, r *gin.Engine, caller uuid.UUID, role participant.Role, participantID string) (int, map[string]any) {
	t.Helper()
	token, err := GenerateToken(caller, "caller@example.com", role)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, "/events/"+uuid.NewString()+"/participants/"+participantID+"/resource", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var body map[string]any
	if w.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body
}

func TestRequireSelfParticipant(t *testing.T) {
	t.Run("[INS-E18] the participant themselves gets through", func(t *testing.T) {
		me := uuid.New()
		status, _ := callAs(t, selfOnlyRouter(), me, participant.RoleParticipant, me.String())
		assert.Equal(t, http.StatusOK, status)
	})

	t.Run("[INS-E18] any other user, an admin or a global organizer is refused with 403 FORBIDDEN", func(t *testing.T) {
		target := uuid.New()
		for _, role := range []participant.Role{participant.RoleParticipant, participant.RoleAdmin, participant.RoleOrganizer} {
			status, body := callAs(t, selfOnlyRouter(), uuid.New(), role, target.String())
			assert.Equal(t, http.StatusForbidden, status, "role %s", role)
			assert.Equal(t, "FORBIDDEN", body["error"], "role %s", role)
			assert.NotEmpty(t, body["message"], "role %s", role)
		}
	})

	t.Run("[INS-E18] a missing or invalid participant id is refused with 400 BAD_REQUEST, also for an admin", func(t *testing.T) {
		for _, role := range []participant.Role{participant.RoleParticipant, participant.RoleAdmin} {
			for _, id := range []string{"not-a-uuid", ""} {
				status, body := callAs(t, selfOnlyRouter(), uuid.New(), role, id)
				assert.Equal(t, http.StatusBadRequest, status, "role %s, id %q", role, id)
				assert.Equal(t, "BAD_REQUEST", body["error"], "role %s, id %q", role, id)
				assert.NotEmpty(t, body["message"], "role %s, id %q", role, id)
			}
		}
	})
}
