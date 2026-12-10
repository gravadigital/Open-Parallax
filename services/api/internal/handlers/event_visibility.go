package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
)

// eventVisibleTo reports whether the caller may see evt. An event in creation is
// visible only to its author and to admins; to anyone else it must look like a
// nonexistent event, so callers answer 404 EVENT_NOT_FOUND.
func eventVisibleTo(c *gin.Context, evt *event.Event) bool {
	if evt.Stage != event.StageCreation {
		return true
	}
	if role, err := auth.GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		return true
	}
	userID, err := auth.GetUserIDFromContext(c)
	return err == nil && userID == evt.AuthorID
}

// respondEventNotFound writes the 404 shared by a missing event and a hidden one.
// It is the permission middleware's own answer, so a management operation does not tell them
// apart either (EVE-E22).
func respondEventNotFound(c *gin.Context) {
	auth.RespondEventNotFound(c)
}

// visibleEvent reads the event of the request and answers 404 EVENT_NOT_FOUND when it does not
// exist or the caller may not see it, before any permission or stage check (EVE-E22, DEC-26).
// It reports whether the request may go on.
func visibleEvent(c *gin.Context, events eventLookup, eventID string) (*event.Event, bool) {
	evt, err := events.GetByID(eventID)
	if err != nil || !eventVisibleTo(c, evt) {
		respondEventNotFound(c)
		return nil, false
	}
	return evt, true
}

// eventLookup is the part of the event repository visibleEvent needs.
type eventLookup interface {
	GetByID(id string) (*event.Event, error)
}

// respondInvalidEventID answers an event id that is not a UUID (EVE-E21).
func respondInvalidEventID(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{
		"error": "Invalid event ID format",
		"code":  "INVALID_EVENT_ID",
	})
}

// respondInvalidSession answers like the authentication middleware does to a session that is not
// valid: its account cannot be read (INS-E21).
func respondInvalidSession(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{
		"error":   "UNAUTHORIZED",
		"message": "Invalid session",
	})
}

// resultsDetailFor reports what a viewer of evt's results may see about how each author
// evaluated (adjustments and their reasons): everything for the event's author and admins,
// only their own proposal for anyone else signed in, and nothing for an anonymous visitor.
func resultsDetailFor(c *gin.Context, evt *event.Event) (seeAll bool, viewer uuid.UUID) {
	if role, err := auth.GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		return true, uuid.Nil
	}
	userID, err := auth.GetUserIDFromContext(c)
	if err != nil {
		return false, uuid.Nil
	}
	return userID == evt.AuthorID, userID
}

// filterResultsDetail removes from ranking the adjustment details the viewer may not see.
func filterResultsDetail(ranking vote.AttachmentResultSlice, seeAll bool, viewer uuid.UUID) vote.AttachmentResultSlice {
	if seeAll || ranking == nil {
		return ranking
	}
	out := make(vote.AttachmentResultSlice, len(ranking))
	for i, r := range ranking {
		if viewer != uuid.Nil && r.ParticipantID == viewer {
			out[i] = r
			continue
		}
		out[i] = r.WithoutEvaluatorDetail()
	}
	return out
}
