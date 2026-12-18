package handlers

import (
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// unusedInvitations is an invitation repository for tests that must never reach it.
type unusedInvitations struct{ postgres.InvitationRepository }

func privateCreateBody(name string, extra map[string]interface{}) map[string]interface{} {
	body := map[string]interface{}{
		"name":        name,
		"description": "An evening of stargazing.",
		"start_date":  dateStr(time.Now().AddDate(0, 0, 5)),
		"end_date":    dateStr(time.Now().AddDate(0, 0, 6)),
	}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func TestCreateEventVisibility(t *testing.T) {
	t.Run("[EVE-01] an event is public by default and has no invitation code", func(t *testing.T) {
		s := newTestEventHandlerSet()
		s.handler.SetInvitations(unusedInvitations{})
		author := participant.NewParticipant("Ana", "Author", "author@example.com")
		s.userRepo.addUser(author)

		w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(), privateCreateBody("Public party", nil))

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		created := jsonBody(t, w)["event"].(map[string]interface{})
		assert.Equal(t, "public", created["visibility"])
		assert.NotContains(t, created, "invitation_code")
		for _, evt := range s.eventRepo.events {
			assert.Equal(t, event.VisibilityPublic, evt.Visibility)
			assert.Nil(t, evt.InvitationCode)
		}
	})

	t.Run("[EVE-01][EVE-16][156-AC-02] a private event is born with its invitation code, which its author gets", func(t *testing.T) {
		s := newTestEventHandlerSet()
		s.handler.SetInvitations(unusedInvitations{})
		author := participant.NewParticipant("Ana", "Author", "author@example.com")
		s.userRepo.addUser(author)

		w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(),
			privateCreateBody("Private party", map[string]interface{}{"visibility": "private"}))

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		created := jsonBody(t, w)["event"].(map[string]interface{})
		assert.Equal(t, "private", created["visibility"])
		code, _ := created["invitation_code"].(string)
		assert.GreaterOrEqual(t, len(code), 22, "at least 128 bits")
		for _, evt := range s.eventRepo.events {
			assert.Equal(t, event.VisibilityPrivate, evt.Visibility)
			require.NotNil(t, evt.InvitationCode)
			assert.Equal(t, code, *evt.InvitationCode)
			assert.NotContains(t, code, evt.ID.String())
		}
	})

	t.Run("[EVE-01] a visibility that is not public or private is refused", func(t *testing.T) {
		s := newTestEventHandlerSet()
		author := participant.NewParticipant("Ana", "Author", "author@example.com")
		s.userRepo.addUser(author)

		w := performAuthedRequest(t, http.MethodPost, s.handler.CreateEvent, nil, author.ID.String(),
			privateCreateBody("Odd party", map[string]interface{}{"visibility": "secret"}))

		require.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
		assert.Empty(t, s.eventRepo.events)
	})
}

func TestEditEventVisibility(t *testing.T) {
	t.Run("[EVE-E25] editing the visibility answers 400 with the detail and changes nothing", func(t *testing.T) {
		s := newTestEventHandlerSet()
		evt := event.NewEvent("Party", "An evening of stargazing.", uuid.New(), time.Now(), time.Now().Add(48*time.Hour), "")
		s.eventRepo.events[evt.ID.String()] = evt

		for _, body := range []map[string]interface{}{
			{"visibility": "private"},
			{"visibility": "private", "name": "Another name"},
		} {
			w := performAuthedRequest(t, http.MethodPatch, s.handler.UpdateEvent,
				gin.Params{{Key: "event_id", Value: evt.ID.String()}}, evt.AuthorID.String(), body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			assert.Equal(t, "VISIBILITY_NOT_EDITABLE", resp["code"])
			assert.NotEmpty(t, resp["details"])
		}
		assert.Empty(t, s.eventRepo.updated)
		assert.Equal(t, event.VisibilityPublic, evt.Visibility)
	})
}

func TestInvitationCode(t *testing.T) {
	t.Run("[156-AC-02] the invitation code has at least 128 random bits and is different each time", func(t *testing.T) {
		seen := map[string]bool{}
		for i := 0; i < 100; i++ {
			code, err := event.NewInvitationCode()
			require.NoError(t, err)
			assert.GreaterOrEqual(t, len(code)*6, 128, "base64url digits carry 6 bits each")
			assert.False(t, seen[code])
			seen[code] = true
		}
	})

	t.Run("[EVE-16] only the current code of a private event matches", func(t *testing.T) {
		evt := event.NewEvent("Party", "desc", uuid.New(), time.Now(), time.Now(), "")
		code := "abc"
		evt.InvitationCode = &code
		assert.False(t, evt.InvitationCodeMatches("abc"), "a public event has no code")
		evt.Visibility = event.VisibilityPrivate
		assert.True(t, evt.InvitationCodeMatches("abc"))
		assert.False(t, evt.InvitationCodeMatches("abd"))
		assert.False(t, evt.InvitationCodeMatches(""))
	})

	t.Run("[EVE-18] invited emails are compared without upper or lower case; an invalid one is refused", func(t *testing.T) {
		email, ok := event.NormalizeInvitationEmail("  Ana.Perez@Example.COM ")
		assert.True(t, ok)
		assert.Equal(t, "ana.perez@example.com", email)
		for _, bad := range []string{"", "no-at-sign", "Ana <ana@example.com>", "a@b@c"} {
			_, ok := event.NormalizeInvitationEmail(bad)
			assert.False(t, ok, bad)
		}
	})
}
