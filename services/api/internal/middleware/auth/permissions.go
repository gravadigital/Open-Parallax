package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// RespondEventNotFound writes the 404 shared by a missing event and one in creation that the
// caller may not see, so both answer byte for byte the same (EVE-E22).
func RespondEventNotFound(c *gin.Context) {
	c.JSON(404, gin.H{
		"error": "Event not found",
		"code":  "EVENT_NOT_FOUND",
	})
}

// InvitationCodeHeader is the header a request brings the invitation code of a private event in
// (EVE-16). A header, not the URL, so the code never reaches the access logs.
const InvitationCodeHeader = "X-Invitation-Code"

// InvitationCodeOf returns the invitation code the request brings, if any.
func InvitationCodeOf(c *gin.Context) string {
	return c.GetHeader(InvitationCodeHeader)
}

// EventAccessStore answers whether an account reaches a private event by itself: registered in it,
// or with its verified email in the list of invitees (EVE-18, EVE-E22).
type EventAccessStore interface {
	PrivateEventAccess(eventID, userID uuid.UUID) (postgres.PrivateAccess, error)
}

var accessStore EventAccessStore

// SetEventAccessStore sets where EventVisibleTo reads the access of an account to a private event.
// Without one, a private event is visible only to its author, the admins and whoever brings its
// current invitation code.
func SetEventAccessStore(store EventAccessStore) {
	accessStore = store
}

// EventVisibleTo reports whether the caller may see evt; to anyone who may not, it must look like a
// nonexistent event (EVE-E22). An event in creation is visible only to its author and to admins. A
// private one, to its author, the admins, its registered participants, whoever brings its current
// invitation code and the accounts with their verified email in its list (DEC-56).
func EventVisibleTo(c *gin.Context, evt *event.Event) bool {
	if role, err := GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		return true
	}
	userID, err := GetUserIDFromContext(c)
	signedIn := err == nil
	if signedIn && userID == evt.AuthorID {
		return true
	}
	if evt.Stage == event.StageCreation {
		return false
	}
	if !evt.IsPrivate() {
		return true
	}
	if evt.InvitationCodeMatches(InvitationCodeOf(c)) {
		return true
	}
	if !signedIn || accessStore == nil {
		return false
	}
	access, err := accessStore.PrivateEventAccess(evt.ID, userID)
	return err == nil && access.Any()
}

// RespondInvalidEventID writes the 400 of an event id that is missing or is not a UUID (EVE-E21),
// in the handlers' shape.
func RespondInvalidEventID(c *gin.Context) {
	c.JSON(400, gin.H{
		"error": "Invalid event ID format",
		"code":  "INVALID_EVENT_ID",
	})
}

// RequireWellFormedIDs checks the format of the identifiers of the URL before anything else on
// the operations a participant makes on their own behalf: a missing or malformed event id answers
// 400 INVALID_EVENT_ID, and a missing or malformed participant id 400 BAD_REQUEST, before the event
// is looked up (EVE-E22), before the permission (INS-E18) and before the stage (EVE-E21).
func RequireWellFormedIDs() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, err := uuid.Parse(c.Param("event_id")); err != nil {
			RespondInvalidEventID(c)
			c.Abort()
			return
		}
		if !participantIDWellFormed(c) {
			c.Abort()
			return
		}
		c.Next()
	}
}

// participantIDWellFormed answers 400 BAD_REQUEST, in the permission middlewares' shape, when
// the participant id of the URL is missing or is not a UUID (INS-E18), and reports whether it is
// well formed.
func participantIDWellFormed(c *gin.Context) bool {
	participantIDStr := c.Param("participant_id")
	if participantIDStr == "" {
		c.JSON(400, gin.H{
			"error":   "BAD_REQUEST",
			"message": "Participant ID is required",
		})
		return false
	}
	if _, err := uuid.Parse(participantIDStr); err != nil {
		c.JSON(400, gin.H{
			"error":   "BAD_REQUEST",
			"message": "Invalid participant ID format",
		})
		return false
	}
	return true
}

// RequireVisibleEvent answers 404 EVENT_NOT_FOUND when the event of the URL does not exist or the
// caller may not see it. It goes before the permission middlewares, so a missing or hidden event
// is refused as such before any permission is looked at (EVE-E22, DEC-26). It runs after
// RequireWellFormedIDs; a malformed id that still reaches it is refused without looking the event
// up (EVE-E21).
func RequireVisibleEvent(eventRepo postgres.EventRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		eventID, err := uuid.Parse(c.Param("event_id"))
		if err != nil {
			RespondInvalidEventID(c)
			c.Abort()
			return
		}
		evt, err := eventRepo.GetByID(eventID.String())
		if err != nil || !EventVisibleTo(c, evt) {
			RespondEventNotFound(c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireEventOwner is a middleware that checks if the user is the owner of the event
// or has admin privileges. Any other role, the organizer of sessions issued before #642
// included, acts only on its own events (VOT-E19, DEC-21).
func RequireEventOwner(eventRepo postgres.EventRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get user info from context
		userID, err := GetUserIDFromContext(c)
		if err != nil {
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "User ID not found in context",
			})
			c.Abort()
			return
		}

		userRole, err := GetUserRoleFromContext(c)
		if err != nil {
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "User role not found in context",
			})
			c.Abort()
			return
		}

		// Admins can do anything
		if userRole == participant.RoleAdmin {
			c.Next()
			return
		}

		// Get event ID from URL parameter
		eventIDStr := c.Param("event_id")
		if eventIDStr == "" {
			c.JSON(400, gin.H{
				"error":   "BAD_REQUEST",
				"message": "Event ID is required",
			})
			c.Abort()
			return
		}

		eventID, err := uuid.Parse(eventIDStr)
		if err != nil {
			c.JSON(400, gin.H{
				"error":   "BAD_REQUEST",
				"message": "Invalid event ID format",
			})
			c.Abort()
			return
		}

		// Existence and visibility come before the permission: an event in creation exists only
		// for its author and the admins, so to anyone else it answers exactly like a missing one,
		// never 403 (EVE-E22, DEC-26).
		evt, err := eventRepo.GetByID(eventID.String())
		if err != nil || !EventVisibleTo(c, evt) {
			RespondEventNotFound(c)
			c.Abort()
			return
		}

		// Check if user is the event author
		if evt.AuthorID != userID {
			c.JSON(403, gin.H{
				"error":   "FORBIDDEN",
				"message": "Only the event creator or an admin can perform this action",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireSelfParticipant lets the request through only when the session's user is the
// participant named in the URL. Nobody acts on a participant's behalf: not the event author,
// not an admin (INS-E18, DEC-11). It runs after RequireWellFormedIDs and, where the operation looks
// the event up, after RequireVisibleEvent (EVE-E22), and before any stage or registration check; it
// never looks at the event.
func RequireSelfParticipant() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, err := GetUserIDFromContext(c)
		if err != nil {
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "User ID not found in context",
			})
			c.Abort()
			return
		}

		if !participantIDWellFormed(c) {
			c.Abort()
			return
		}
		participantID := uuid.MustParse(c.Param("participant_id"))

		if userID != participantID {
			c.JSON(403, gin.H{
				"error":   "FORBIDDEN",
				"message": "You can only act on your own resources",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
