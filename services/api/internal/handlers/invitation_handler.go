package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// invitationSends tracks the invitation emails in flight, so a test can wait for them.
type invitationSends struct{ wg sync.WaitGroup }

// SetInvitations gives the handler the invitations of private events (#156): without them a
// private event cannot be created nor its invitations managed.
func (h *EventHandler) SetInvitations(repo postgres.InvitationRepository) {
	h.invitations = repo
}

// waitInvitations waits for the invitation emails sent in the background.
func (h *EventHandler) waitInvitations() {
	h.sends.wg.Wait()
}

// managesEvent reports whether the caller is the event's author or an admin: they see the
// invitation link and the list of invitees (EVE-16, EVE-18, DEC-20).
func managesEvent(c *gin.Context, evt *event.Event) bool {
	if role, err := auth.GetUserRoleFromContext(c); err == nil && role == participant.RoleAdmin {
		return true
	}
	userID, err := auth.GetUserIDFromContext(c)
	return err == nil && userID == evt.AuthorID
}

// withInvitationCode adds the invitation code of a private event to its payload for its author and
// the admins, who copy the invitation link in any stage (EVE-16).
func withInvitationCode(c *gin.Context, evt *event.Event, payload gin.H) gin.H {
	if evt.IsPrivate() && evt.InvitationCode != nil && managesEvent(c, evt) {
		payload["invitation_code"] = *evt.InvitationCode
	}
	return payload
}

// managedEvent reads the event of a management operation on invitations. RequireEventOwner already
// answered a hidden event and another user; an admin reaches here for any id, so a missing event
// still answers 404 (EVE-E22).
func (h *EventHandler) managedEvent(c *gin.Context) (*event.Event, bool) {
	evt, err := h.eventRepo.GetByID(c.Param("event_id"))
	if err != nil {
		respondEventNotFound(c)
		return nil, false
	}
	return evt, true
}

func respondEventNotPrivate(c *gin.Context) {
	c.JSON(http.StatusConflict, gin.H{
		"error": "The event is not private",
		"code":  "EVENT_NOT_PRIVATE",
	})
}

// respondInvitationError answers a refusal of the invitation repository, or a 500 for anything
// else (EVE-E23, NFR-04).
func (h *EventHandler) respondInvitationError(c *gin.Context, eventID string, err error) {
	var stage *postgres.InvitationStageError
	var limit *postgres.InvitationLimitError
	switch {
	case errors.Is(err, postgres.ErrEventNotPrivate):
		respondEventNotPrivate(c)
	case errors.As(err, &stage):
		c.JSON(http.StatusConflict, gin.H{
			"error":         "The invitees can only be edited in creation or participation, with the event not cancelled",
			"code":          "INVALID_INVITATION_STAGE",
			"current_stage": stage.Stage.String(),
			"is_cancelled":  stage.Cancelled,
		})
	case errors.As(err, &limit):
		c.JSON(http.StatusBadRequest, gin.H{
			"error":         "The invitees would exceed the maximum per event",
			"code":          "INVITATION_LIMIT_EXCEEDED",
			"max":           limit.Max,
			"current_count": limit.Count,
		})
	case errors.Is(err, postgres.ErrInvitationNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Invitation not found",
			"code":  "INVITATION_NOT_FOUND",
		})
	default:
		h.log.Error("failed to update the invitations", "event_id", eventID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update the invitations",
			"code":  "DB_UPDATE_ERROR",
		})
	}
}

// RegenerateInvitationCode handles POST /api/v1/events/{event_id}/invitation-code: the author or an
// admin replaces the invitation link of a private event, in any stage; the previous one stops
// giving access (EVE-17, EVE-E28, GAR-30).
func (h *EventHandler) RegenerateInvitationCode(c *gin.Context) {
	evt, ok := h.managedEvent(c)
	if !ok {
		return
	}
	if !evt.IsPrivate() {
		respondEventNotPrivate(c)
		return
	}
	code, err := h.invitations.RegenerateInvitationCode(evt.ID)
	if err != nil {
		h.respondInvitationError(c, evt.ID.String(), err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"invitation_code": code}})
}

// invitationsPayload is the list of invitees as its author and the admins see it: each email, when
// it was added and whether the invitation email was sent (EVE-18, EVE-19).
func (h *EventHandler) invitationsPayload(c *gin.Context, evt *event.Event) bool {
	list, err := h.invitations.ListInvitations(evt.ID)
	if err != nil {
		h.log.Error("failed to list the invitees", "event_id", evt.ID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to retrieve the invitees",
			"code":  "RETRIEVAL_ERROR",
		})
		return false
	}
	items := make([]gin.H, 0, len(list))
	for _, inv := range list {
		items = append(items, gin.H{
			"id":          inv.ID.String(),
			"email":       inv.Email,
			"invited_at":  inv.InvitedAt,
			"notified":    inv.NotifiedAt != nil,
			"notified_at": inv.NotifiedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"data":       items,
		"max":        h.config.Invitations.MaxPerEvent,
		"visibility": string(evt.Visibility),
	})
	return true
}

// ListInvitations handles GET /api/v1/events/{event_id}/invitations: the invitees of the event, only
// for its author and the admins (EVE-18, DEC-20). A public event has none.
func (h *EventHandler) ListInvitations(c *gin.Context) {
	evt, ok := h.managedEvent(c)
	if !ok {
		return
	}
	h.invitationsPayload(c, evt)
}

// AddInvitationsRequest is the body of POST /events/{event_id}/invitations.
type AddInvitationsRequest struct {
	Emails []string `json:"emails" binding:"required"`
}

// AddInvitations handles POST /api/v1/events/{event_id}/invitations: the author or an admin adds
// several emails at once to the list of a private event, in creation or participation and not
// cancelled, up to the maximum; an email already in the list changes nothing. In participation the
// new invitees get the invitation email (EVE-18, EVE-E26, EVE-E27, EVE-E28, NOT-13).
func (h *EventHandler) AddInvitations(c *gin.Context) {
	evt, ok := h.managedEvent(c)
	if !ok {
		return
	}
	var req AddInvitationsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": "emails must be a list of emails",
		})
		return
	}
	emails, details := normalizeInvitationEmails(req.Emails)
	if details != "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"code":    "INVALID_PAYLOAD",
			"details": details,
		})
		return
	}
	if err := h.invitations.AddInvitations(evt.ID, emails, h.config.Invitations.MaxPerEvent, time.Now()); err != nil {
		h.respondInvitationError(c, evt.ID.String(), err)
		return
	}
	// The invitations are claimed before answering, so the list already shows them as sent
	// (EVE-19); the emails go in the background (NOT-11).
	if current, err := h.eventRepo.GetByID(evt.ID.String()); err == nil {
		h.sendPendingInvitations(current)
	}
	h.invitationsPayload(c, evt)
}

// normalizeInvitationEmails trims and lower-cases each email and drops the repeated ones. It
// describes the first invalid one by its position, never by its value (personal data).
func normalizeInvitationEmails(raw []string) ([]string, string) {
	if len(raw) == 0 {
		return nil, "emails must have at least one email"
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for i, r := range raw {
		email, ok := event.NormalizeInvitationEmail(r)
		if !ok {
			return nil, "emails[" + strconv.Itoa(i) + "] is not a valid email"
		}
		if !seen[email] {
			seen[email] = true
			out = append(out, email)
		}
	}
	return out, ""
}

// RemoveInvitation handles DELETE /api/v1/events/{event_id}/invitations/{invitation_id}: the author
// or an admin removes an email from the list of a private event, in creation or participation and
// not cancelled. Whoever already registered keeps their access (EVE-18, EVE-E27, EVE-E28).
func (h *EventHandler) RemoveInvitation(c *gin.Context) {
	evt, ok := h.managedEvent(c)
	if !ok {
		return
	}
	if !evt.IsPrivate() {
		respondEventNotPrivate(c)
		return
	}
	invitationID, err := uuid.Parse(c.Param("invitation_id"))
	if err != nil {
		h.respondInvitationError(c, evt.ID.String(), postgres.ErrInvitationNotFound)
		return
	}
	if err := h.invitations.RemoveInvitation(evt.ID, invitationID, time.Now()); err != nil {
		h.respondInvitationError(c, evt.ID.String(), err)
		return
	}
	h.invitationsPayload(c, evt)
}

// sendPendingInvitations sends, in the background, the invitation email to every invitee of the list
// that never got it, when the event is private, in participation and not cancelled, and emails are
// enabled: otherwise they stay pending (NOT-11, NOT-13). Each email is claimed, within the request,
// before it is sent, so it goes at most once; one that cannot be sent is left pending again.
func (h *EventHandler) sendPendingInvitations(evt *event.Event) {
	if h.invitations == nil || !evt.IsPrivate() || evt.IsCancelled || evt.Stage != event.StageParticipation {
		return
	}
	if h.emailService == nil || !h.emailService.Enabled() {
		return
	}
	organizer := evt.Organizer
	if organizer == "" {
		if author, err := h.userRepo.GetByID(evt.AuthorID.String()); err == nil {
			organizer = author.Name
		}
	}
	deadline := ""
	if evt.ParticipationEstimatedEndDate != nil {
		deadline = evt.ParticipationEstimatedEndDate.Format("2006-01-02")
	}
	eventURL := h.config.Server.FrontendURL + evt.ShareableLink

	claimed, err := h.invitations.ClaimPendingInvitations(evt.ID, time.Now())
	if err != nil {
		h.log.Warn("failed to claim the pending invitations", "event_id", evt.ID, "error", err)
		return
	}
	if len(claimed) == 0 {
		return
	}
	h.sends.wg.Add(1)
	go func() {
		defer h.sends.wg.Done()
		ids := make(map[string]uuid.UUID, len(claimed))
		emails := make([]string, 0, len(claimed))
		for _, inv := range claimed {
			ids[inv.Email] = inv.ID
			emails = append(emails, inv.Email)
		}
		for _, failed := range h.emailService.SendInvitations(evt.Name, organizer, deadline, eventURL, emails) {
			if err := h.invitations.UnclaimInvitation(ids[failed]); err != nil {
				h.log.Warn("failed to leave an invitation pending", "event_id", evt.ID, "error", err)
			}
		}
	}()
}
