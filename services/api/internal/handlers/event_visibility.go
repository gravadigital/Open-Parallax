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

// eventVisibleTo reports whether the caller may see evt: an event in creation only by its author
// and the admins; to anyone else it answers 404 EVENT_NOT_FOUND (EVE-E22).
func eventVisibleTo(c *gin.Context, evt *event.Event) bool {
	return auth.EventVisibleTo(c, evt)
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

// respondInvalidEventID answers an event id that is missing or is not a UUID (EVE-E21), with the
// same body as RequireWellFormedIDs.
func respondInvalidEventID(c *gin.Context) {
	auth.RespondInvalidEventID(c)
}

// wellFormedParticipantPath checks the identifiers of a participant's own operation before
// anything else: a missing or malformed event id answers 400 INVALID_EVENT_ID (EVE-E21) and a
// malformed participant id 400 «Invalid participant_id format» (VOT-E14). It reports whether the
// request may go on.
func wellFormedParticipantPath(c *gin.Context, eventID, participantID string) bool {
	if _, err := uuid.Parse(eventID); err != nil {
		respondInvalidEventID(c)
		return false
	}
	if _, err := uuid.Parse(participantID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid participant_id format"})
		return false
	}
	return true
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
// evaluated: everything for the event's author and admins (seeAll), only their own proposal for
// anyone else signed in, and nothing for an anonymous visitor.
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

// publicResult is a proposal with a position in G′ as whoever does not see the detail of the
// adjustments gets it (RES-05): its score, votes and average position, but not its position in G.
type publicResult struct {
	AttachmentID    uuid.UUID `json:"attachment_id"`
	Filename        string    `json:"filename"`
	ParticipantID   uuid.UUID `json:"participant_id"`
	ParticipantName string    `json:"participant_name,omitempty"`
	AdjustedRank    int       `json:"adjusted_rank"`
	MBCScore        float64   `json:"mbc_score"`
	VoteCount       int       `json:"vote_count"`
	AverageRank     float64   `json:"average_rank"`
}

func publicResultOf(r vote.AttachmentResult) publicResult {
	return publicResult{
		AttachmentID:    r.AttachmentID,
		Filename:        r.Filename,
		ParticipantID:   r.ParticipantID,
		ParticipantName: r.ParticipantName,
		AdjustedRank:    r.AdjustedRank,
		MBCScore:        r.MBCScore,
		VoteCount:       r.VoteCount,
		AverageRank:     r.AverageRank,
	}
}

// publicRanking returns G′ as a viewer who does not see the detail gets it: only the proposals
// with a position, in their order. The proposals without one (excluded for not evaluating, or
// nobody voted on them) are left out, except the viewer's own, which comes complete at the end
// with why it has no position (RES-05, DEC-04, DEC-30).
func publicRanking(ranking vote.AttachmentResultSlice, viewer uuid.UUID) []any {
	if ranking == nil {
		return nil
	}
	out := make([]any, 0, len(ranking))
	var own []any
	for _, r := range ranking {
		isOwn := viewer != uuid.Nil && r.ParticipantID == viewer
		switch {
		case !r.HasAdjustedPosition():
			if isOwn {
				own = append(own, r)
			}
		case isOwn:
			out = append(out, r)
		default:
			out = append(out, publicResultOf(r))
		}
	}
	return append(out, own...)
}
