//go:build integration
// +build integration

package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/email"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

// privateHandler is the event handler over the real repositories of db, with the invitations of
// private events and a maximum of max invitees.
func privateHandler(db *gorm.DB, users postgres.UserRepository, max int) *EventHandler {
	if users == nil {
		users = postgres.NewPostgresUserRepository(db)
	}
	cfg := &config.Config{}
	cfg.Invitations.MaxPerEvent = max
	h := NewEventHandler(postgres.NewPostgresEventRepository(db), users, postgres.NewPostgresAttachmentRepository(db),
		postgres.NewPostgresVoteRepository(db), postgres.NewPostgresVotingSetupRepository(db), nil, nil, cfg, nil)
	h.SetInvitations(postgres.NewPostgresInvitationRepository(db))
	return h
}

// seedPrivateEvent commits a private event in the given stage, with its code, and returns its id,
// its author and its code. The api reads the access of the accounts from db.
func seedPrivateEvent(t *testing.T, db *gorm.DB, stage event.Stage) (uuid.UUID, uuid.UUID, string) {
	t.Helper()
	auth.SetEventAccessStore(postgres.NewPostgresInvitationRepository(db))
	id, author := uuid.New(), uuid.New()
	code, err := event.NewInvitationCode()
	require.NoError(t, err)
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, email, email_verified_at) VALUES (?, 'Author', ?, NOW())`,
		author, author.String()+"@example.com").Error)
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link,
			participation_estimated_end_date, max_participants, visibility, invitation_code)
		 VALUES (?, ?, 'Private event description', ?, NOW(), NOW() + INTERVAL '30 days', ?, ?,
			CURRENT_DATE + 7, 20, 'private', ?)`,
		id, "Private "+id.String(), author, string(stage), "/events/"+id.String(), code).Error)
	t.Cleanup(func() { removeEvent(t, db, id) })
	require.NoError(t, db.Exec(`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'creator', NOW())`,
		id, author).Error)
	return id, author, code
}

// accountWithEmail commits an account with that email, verified or not.
func accountWithEmail(t *testing.T, db *gorm.DB, email string, verified bool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	verifiedAt := interface{}(nil)
	if verified {
		verifiedAt = time.Now()
	}
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, email, email_verified_at) VALUES (?, 'Guest', ?, ?)`,
		id, email, verifiedAt).Error)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM event_participants WHERE user_id = ?`, id)
		db.Exec(`DELETE FROM users WHERE id = ?`, id)
	})
	return id
}

// asCaller sets on c the session of userID (none with uuid.Nil), its role and the invitation code.
func asCaller(c *gin.Context, userID uuid.UUID, role participant.Role, code string) {
	if userID != uuid.Nil {
		c.Set("user_id", userID.String())
		c.Set("user_role", role)
	}
	if code != "" {
		c.Request.Header.Set(auth.InvitationCodeHeader, code)
	}
}

func getEventAs(h *EventHandler, eventID, userID uuid.UUID, role participant.Role, code string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	asCaller(c, userID, role, code)
	h.GetEvent(c)
	return w
}

func registerAs(h *EventHandler, eventID, userID uuid.UUID, role participant.Role, code string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	asCaller(c, userID, role, code)
	h.RegisterParticipant(c)
	return w
}

func addInvitees(h *EventHandler, eventID, author uuid.UUID, emails ...string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]interface{}{"emails": emails})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	asCaller(c, author, participant.RoleParticipant, "")
	h.AddInvitations(c)
	return w
}

func removeInvitee(h *EventHandler, eventID, author, invitationID uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodDelete, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}, {Key: "invitation_id", Value: invitationID.String()}}
	asCaller(c, author, participant.RoleParticipant, "")
	h.RemoveInvitation(c)
	return w
}

func regenerateCode(h *EventHandler, eventID, author uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	asCaller(c, author, participant.RoleParticipant, "")
	h.RegenerateInvitationCode(c)
	return w
}

func activeInvitations(t *testing.T, db *gorm.DB, eventID uuid.UUID) []event.Invitation {
	t.Helper()
	list, err := postgres.NewPostgresInvitationRepository(db).ListInvitations(eventID)
	require.NoError(t, err)
	return list
}

func isRegistered(t *testing.T, db *gorm.DB, eventID, userID uuid.UUID) bool {
	t.Helper()
	var n int
	require.NoError(t, db.Raw(`SELECT count(*) FROM event_participants WHERE event_id = ? AND user_id = ?`, eventID, userID).Scan(&n).Error)
	return n == 1
}

func TestPrivateEventAccess(t *testing.T) {
	db := committedDB(t)
	h := privateHandler(db, nil, 200)
	none := participant.RoleParticipant

	t.Run("[EVE-16][EVE-E22] the current invitation code opens a private event with or without a session; without it the event does not exist", func(t *testing.T) {
		id, _, code := seedPrivateEvent(t, db, event.StageParticipation)
		stranger := verifiedAccount(t, db)

		assert.Equal(t, http.StatusOK, getEventAs(h, id, uuid.Nil, none, code).Code)
		assert.Equal(t, http.StatusOK, getEventAs(h, id, stranger, none, code).Code)

		missing := getEventAs(h, uuid.New(), stranger, none, "")
		hidden := getEventAs(h, id, stranger, none, "")
		assert.Equal(t, http.StatusNotFound, hidden.Code)
		assert.Equal(t, missing.Body.String(), hidden.Body.String(), "a hidden private event answers like a missing one")
		assert.Equal(t, http.StatusNotFound, getEventAs(h, id, uuid.Nil, none, "wrong-code").Code)
	})

	t.Run("[EVE-16] the author and an admin see the invitation code; whoever enters with it does not get it", func(t *testing.T) {
		id, author, code := seedPrivateEvent(t, db, event.StageParticipation)

		for _, w := range []*httptest.ResponseRecorder{
			getEventAs(h, id, author, none, ""),
			getEventAs(h, id, uuid.New(), participant.RoleAdmin, ""),
		} {
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			data := jsonBody(t, w)["data"].(map[string]interface{})
			assert.Equal(t, "private", data["visibility"])
			assert.Equal(t, code, data["invitation_code"])
		}
		data := jsonBody(t, getEventAs(h, id, uuid.Nil, none, code))["data"].(map[string]interface{})
		assert.Equal(t, "private", data["visibility"])
		assert.NotContains(t, data, "invitation_code")
	})

	t.Run("[EVE-18] an account with its verified email in the list, whatever its case, sees the event and registers; an unverified one does not", func(t *testing.T) {
		id, author, _ := seedPrivateEvent(t, db, event.StageParticipation)
		email := "Guest." + uuid.NewString()[:8] + "@Example.com"
		guest := accountWithEmail(t, db, email, true)
		unverifiedEmail := "pending." + uuid.NewString()[:8] + "@example.com"
		unverified := accountWithEmail(t, db, unverifiedEmail, false)

		w := addInvitees(h, id, author, strings.ToUpper(email), unverifiedEmail)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		assert.Equal(t, http.StatusOK, getEventAs(h, id, guest, none, "").Code)
		assert.Equal(t, http.StatusNotFound, getEventAs(h, id, unverified, none, "").Code)
		w = registerAs(h, id, guest, none, "")
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	})

	t.Run("[EVE-18][EVE-17] removing an email or regenerating the code does not take the access away from who registered with them", func(t *testing.T) {
		id, author, code := seedPrivateEvent(t, db, event.StageParticipation)
		email := "kept." + uuid.NewString()[:8] + "@example.com"
		byEmail := accountWithEmail(t, db, email, true)
		byCode := verifiedAccount(t, db)
		require.Equal(t, http.StatusOK, addInvitees(h, id, author, email).Code)
		require.Equal(t, http.StatusCreated, registerAs(h, id, byEmail, none, "").Code)
		require.Equal(t, http.StatusCreated, registerAs(h, id, byCode, none, code).Code)

		list := activeInvitations(t, db, id)
		require.Len(t, list, 1)
		require.Equal(t, http.StatusOK, removeInvitee(h, id, author, list[0].ID).Code)
		w := regenerateCode(h, id, author)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		newCode := jsonBody(t, w)["data"].(map[string]interface{})["invitation_code"].(string)

		assert.NotEqual(t, code, newCode, "[156-AC-02] the code changes when regenerated")
		assert.Equal(t, http.StatusOK, getEventAs(h, id, byEmail, none, "").Code)
		assert.Equal(t, http.StatusOK, getEventAs(h, id, byCode, none, "").Code)
		assert.Equal(t, http.StatusNotFound, getEventAs(h, id, uuid.Nil, none, code).Code, "the previous link stops giving access")
		assert.Equal(t, http.StatusOK, getEventAs(h, id, uuid.Nil, none, newCode).Code)
	})

	t.Run("[INS-E24][INV-17] an admin without an invitation sees the private event but does not register: 403 NOT_INVITED; with the code, it does", func(t *testing.T) {
		id, _, code := seedPrivateEvent(t, db, event.StageParticipation)
		admin := verifiedAccount(t, db)
		require.NoError(t, db.Exec(`UPDATE users SET role = 'admin' WHERE id = ?`, admin).Error)

		assert.Equal(t, http.StatusOK, getEventAs(h, id, admin, participant.RoleAdmin, "").Code)
		w := registerAs(h, id, admin, participant.RoleAdmin, "")
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "NOT_INVITED", jsonBody(t, w)["code"])
		assert.False(t, isRegistered(t, db, id, admin))

		require.Equal(t, http.StatusCreated, registerAs(h, id, admin, participant.RoleAdmin, code).Code)
	})

	t.Run("[INS-E24] an admin already registered who registers again without an invitation gets 403 NOT_INVITED before the previous registration; anyone else, 409 ALREADY_REGISTERED", func(t *testing.T) {
		id, _, code := seedPrivateEvent(t, db, event.StageParticipation)
		admin := verifiedAccount(t, db)
		require.NoError(t, db.Exec(`UPDATE users SET role = 'admin' WHERE id = ?`, admin).Error)
		participantAccount := verifiedAccount(t, db)
		require.Equal(t, http.StatusCreated, registerAs(h, id, admin, participant.RoleAdmin, code).Code)
		require.Equal(t, http.StatusCreated, registerAs(h, id, participantAccount, none, code).Code)

		w := registerAs(h, id, admin, participant.RoleAdmin, "")
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "NOT_INVITED", jsonBody(t, w)["code"])

		w = registerAs(h, id, participantAccount, none, "")
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "ALREADY_REGISTERED", jsonBody(t, w)["code"])
	})

	t.Run("[EXP-01] the public list does not show a private event, not even to its author", func(t *testing.T) {
		id, author, _ := seedPrivateEvent(t, db, event.StageParticipation)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/test?limit=100&q="+id.String(), nil)
		asCaller(c, author, none, "")
		h.GetAllEvents(c)
		require.Equal(t, http.StatusOK, w.Code)
		resp := jsonBody(t, w)
		assert.Empty(t, resp["data"])
		assert.Equal(t, map[string]interface{}{"participation": float64(0), "voting": float64(0), "results": float64(0)}, resp["stage_counts"])
	})
}

func TestPrivateEventInvitationsRules(t *testing.T) {
	db := committedDB(t)

	t.Run("[EVE-18] adding an email already in the list changes nothing", func(t *testing.T) {
		h := privateHandler(db, nil, 200)
		id, author, _ := seedPrivateEvent(t, db, event.StageCreation)
		email := "same." + uuid.NewString()[:8] + "@example.com"
		require.Equal(t, http.StatusOK, addInvitees(h, id, author, email).Code)
		before := activeInvitations(t, db, id)
		require.Equal(t, http.StatusOK, addInvitees(h, id, author, email, " "+strings.ToUpper(email)+" ").Code)
		assert.Equal(t, before, activeInvitations(t, db, id))
	})

	t.Run("[EVE-E26] emails that would leave the list above the maximum answer 400 with the maximum and the count, and none is added", func(t *testing.T) {
		h := privateHandler(db, nil, 2)
		id, author, _ := seedPrivateEvent(t, db, event.StageCreation)
		require.Equal(t, http.StatusOK, addInvitees(h, id, author, "one."+uuid.NewString()[:8]+"@example.com").Code)

		w := addInvitees(h, id, author, "two."+uuid.NewString()[:8]+"@example.com", "three."+uuid.NewString()[:8]+"@example.com")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "INVITATION_LIMIT_EXCEEDED", resp["code"])
		assert.Equal(t, float64(2), resp["max"])
		assert.Equal(t, float64(1), resp["current_count"])
		assert.Len(t, activeInvitations(t, db, id), 1)
	})

	t.Run("[EVE-E27] the list is not edited in voting or with the event cancelled: 409 with the stage", func(t *testing.T) {
		h := privateHandler(db, nil, 200)
		voting, author, _ := seedPrivateEvent(t, db, event.StageVoting)
		w := addInvitees(h, voting, author, "late."+uuid.NewString()[:8]+"@example.com")
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_INVITATION_STAGE", jsonBody(t, w)["code"])
		assert.Equal(t, "voting", jsonBody(t, w)["current_stage"])

		cancelled, author2, _ := seedPrivateEvent(t, db, event.StageParticipation)
		require.NoError(t, db.Exec(`UPDATE events SET is_cancelled = true WHERE id = ?`, cancelled).Error)
		w = addInvitees(h, cancelled, author2, "late."+uuid.NewString()[:8]+"@example.com")
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, true, jsonBody(t, w)["is_cancelled"])
		assert.Empty(t, activeInvitations(t, db, cancelled))
	})

	t.Run("[EVE-E28] regenerating the link or editing the list of a public event answers 409 EVENT_NOT_PRIVATE", func(t *testing.T) {
		h := privateHandler(db, nil, 200)
		id := seedCapacityEvent(t, db, 5, 0)
		var authorText string
		require.NoError(t, db.Raw(`SELECT author_id::text FROM events WHERE id = ?`, id).Row().Scan(&authorText))
		author := uuid.MustParse(authorText)
		for _, w := range []*httptest.ResponseRecorder{
			regenerateCode(h, id, author),
			addInvitees(h, id, author, "x."+uuid.NewString()[:8]+"@example.com"),
			removeInvitee(h, id, author, uuid.New()),
		} {
			require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
			assert.Equal(t, "EVENT_NOT_PRIVATE", jsonBody(t, w)["code"])
		}
	})

	t.Run("[156-AC-01] an event written without a visibility is public and has no code; a private one without a code is refused by the database", func(t *testing.T) {
		id := seedCapacityEvent(t, db, 5, 0)
		var row struct {
			Visibility     string
			InvitationCode *string
		}
		require.NoError(t, db.Raw(`SELECT visibility, invitation_code FROM events WHERE id = ?`, id).Scan(&row).Error)
		assert.Equal(t, "public", row.Visibility)
		assert.Nil(t, row.InvitationCode)
		assert.Error(t, db.Exec(`UPDATE events SET visibility = 'private' WHERE id = ?`, id).Error)
		assert.Error(t, db.Exec(`INSERT INTO event_invitations (event_id, email) VALUES (?, 'x@example.com')`, id).Error,
			"a public event has no invitations")
	})
}

func TestPrivateEventConcurrency(t *testing.T) {
	t.Run("[GAR-30][INV-17] a registration with the code waits for a regeneration in progress and, once it commits, is refused as if the event did not exist", func(t *testing.T) {
		db := committedDB(t)
		id, _, code := seedPrivateEvent(t, db, event.StageParticipation)
		account := verifiedAccount(t, db)
		newCode, err := event.NewInvitationCode()
		require.NoError(t, err)
		regeneration := holdEventRow(t, id, `UPDATE events SET invitation_code = ? WHERE id = ?`, newCode, id)

		done := make(chan struct{})
		var w *httptest.ResponseRecorder
		go func() {
			defer close(done)
			w = registerAs(privateHandler(db, nil, 200), id, account, participant.RoleParticipant, code)
		}()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", done), "the registration waits for the event row")
		require.NoError(t, regeneration.Commit().Error)
		<-done

		require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
		assert.Equal(t, "EVENT_NOT_FOUND", jsonBody(t, w)["code"])
		assert.False(t, isRegistered(t, db, id, account))
	})

	t.Run("[GAR-30][INV-17] an email removed from the list while its account registers leaves it unregistered", func(t *testing.T) {
		db := committedDB(t)
		id, _, _ := seedPrivateEvent(t, db, event.StageParticipation)
		email := "racing." + uuid.NewString()[:8] + "@example.com"
		account := accountWithEmail(t, db, email, true)
		require.NoError(t, db.Exec(`INSERT INTO event_invitations (event_id, email) VALUES (?, ?)`, id, email).Error)
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			require.NoError(t, committedDB(t).Exec(`UPDATE event_invitations SET removed_at = NOW() WHERE event_id = ?`, id).Error)
		}

		w := registerAs(privateHandler(db, users, 200), id, account, participant.RoleParticipant, "")

		require.Nil(t, users.afterCount, "the email was removed between the checks and the write")
		require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
		assert.False(t, isRegistered(t, db, id, account))
	})

	t.Run("[GAR-30][INV-18][EVE-E26] simultaneous additions never leave the list above the maximum", func(t *testing.T) {
		db := committedDB(t)
		id, author, _ := seedPrivateEvent(t, db, event.StageCreation)
		const max, writers = 4, 6
		var wg sync.WaitGroup
		codes := make([]int, writers)
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				h := privateHandler(db, nil, max)
				codes[i] = addInvitees(h, id, author,
					"a"+uuid.NewString()[:8]+"@example.com", "b"+uuid.NewString()[:8]+"@example.com").Code
			}(i)
		}
		wg.Wait()

		ok := 0
		for _, code := range codes {
			if code == http.StatusOK {
				ok++
			} else {
				assert.Equal(t, http.StatusBadRequest, code)
			}
		}
		assert.Equal(t, 2, ok, "two additions of two fill the maximum of four")
		assert.Len(t, activeInvitations(t, db, id), max)
	})
}

func TestPrivateEventInvitationNotice(t *testing.T) {
	db := committedDB(t)
	repo := postgres.NewPostgresInvitationRepository(db)

	t.Run("[NOT-13] each email of the list is claimed for the invitation at most once; a removed one is not, and adding it back does not send it again", func(t *testing.T) {
		id, _, _ := seedPrivateEvent(t, db, event.StageParticipation)
		a, b := "a."+uuid.NewString()[:8]+"@example.com", "b."+uuid.NewString()[:8]+"@example.com"
		require.NoError(t, repo.AddInvitations(id, []string{a, b}, 200, time.Now()))

		first, err := repo.ClaimPendingInvitations(id, time.Now())
		require.NoError(t, err)
		assert.Len(t, first, 2)
		again, err := repo.ClaimPendingInvitations(id, time.Now())
		require.NoError(t, err)
		assert.Empty(t, again, "never twice")

		list := activeInvitations(t, db, id)
		require.NoError(t, repo.RemoveInvitation(id, list[0].ID, time.Now()))
		require.NoError(t, repo.AddInvitations(id, []string{list[0].Email}, 200, time.Now()))
		back, err := repo.ClaimPendingInvitations(id, time.Now())
		require.NoError(t, err)
		assert.Empty(t, back, "an email added back keeps its notice as sent")

		c := "c." + uuid.NewString()[:8] + "@example.com"
		require.NoError(t, repo.AddInvitations(id, []string{c}, 200, time.Now()))
		list = activeInvitations(t, db, id)
		var cID uuid.UUID
		for _, inv := range list {
			if inv.Email == c {
				cID = inv.ID
			}
		}
		require.NoError(t, repo.RemoveInvitation(id, cID, time.Now()))
		removed, err := repo.ClaimPendingInvitations(id, time.Now())
		require.NoError(t, err)
		assert.Empty(t, removed, "a removed email is not notified")
	})

	t.Run("[EVE-19][NOT-13] in participation the list answered after adding already shows the new invitee as notified; a send that fails leaves it pending", func(t *testing.T) {
		h := privateHandler(db, nil, 200)
		cfg := &config.Config{}
		cfg.Email.Enabled = true
		cfg.Email.SMTPHost, cfg.Email.SMTPPort, cfg.Email.TimeoutSeconds = "127.0.0.1", "1", 1
		h.emailService = email.NewEmailService(cfg)
		id, author, _ := seedPrivateEvent(t, db, event.StageParticipation)

		w := addInvitees(h, id, author, "sent."+uuid.NewString()[:8]+"@example.com")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		items := jsonBody(t, w)["data"].([]interface{})
		require.Len(t, items, 1)
		assert.Equal(t, true, items[0].(map[string]interface{})["notified"])

		h.waitInvitations()
		list := activeInvitations(t, db, id)
		require.Len(t, list, 1)
		assert.Nil(t, list[0].NotifiedAt, "the SMTP server does not answer: the notice stays pending")
	})

	t.Run("[NOT-13] an email that could not be sent stays pending", func(t *testing.T) {
		id, _, _ := seedPrivateEvent(t, db, event.StageParticipation)
		a := "a." + uuid.NewString()[:8] + "@example.com"
		require.NoError(t, repo.AddInvitations(id, []string{a}, 200, time.Now()))
		claimed, err := repo.ClaimPendingInvitations(id, time.Now())
		require.NoError(t, err)
		require.Len(t, claimed, 1)
		require.NoError(t, repo.UnclaimInvitation(claimed[0].ID))
		list := activeInvitations(t, db, id)
		require.Len(t, list, 1)
		assert.Nil(t, list[0].NotifiedAt)
	})
}
