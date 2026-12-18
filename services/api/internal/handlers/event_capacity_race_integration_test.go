//go:build integration
// +build integration

package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// countHookUserRepo is the real user repository with a hook that runs once, right after the first
// GetEventParticipants returns: the moment the registration or the edit has counted the registered
// participants and has not written yet.
type countHookUserRepo struct {
	postgres.UserRepository
	afterCount func()
}

func (r *countHookUserRepo) GetEventParticipants(eventID string) ([]*participant.UserWithEventRole, error) {
	participants, err := r.UserRepository.GetEventParticipants(eventID)
	if hook := r.afterCount; hook != nil {
		r.afterCount = nil
		hook()
	}
	return participants, err
}

// capacityHandler is the event handler over the real repositories of db, with users as its user
// repository (nil: the plain one).
func capacityHandler(db *gorm.DB, users postgres.UserRepository) *EventHandler {
	if users == nil {
		users = postgres.NewPostgresUserRepository(db)
	}
	return NewEventHandler(postgres.NewPostgresEventRepository(db), users, postgres.NewPostgresAttachmentRepository(db),
		postgres.NewPostgresVoteRepository(db), postgres.NewPostgresVotingSetupRepository(db), nil, nil, &config.Config{}, nil)
}

// seedCapacityEvent commits an event in participation with the given capacity and as many
// registered participants, the author registered as creator as the api does. It returns the event.
func seedCapacityEvent(t *testing.T, db *gorm.DB, capacity, registered int) uuid.UUID {
	t.Helper()
	id, author := uuid.New(), uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, email, email_verified_at) VALUES (?, 'Author', ?, NOW())`,
		author, author.String()+"@example.com").Error)
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link,
			participation_estimated_end_date, max_participants)
		 VALUES (?, ?, 'Capacity race description', ?, NOW(), NOW() + INTERVAL '30 days', 'participation', ?,
			CURRENT_DATE + 7, ?)`,
		id, "Capacity race "+id.String(), author, id.String(), capacity).Error)
	t.Cleanup(func() { removeEvent(t, db, id) })
	require.NoError(t, db.Exec(`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'creator', NOW())`,
		id, author).Error)
	for i := 0; i < registered; i++ {
		require.NoError(t, db.Exec(`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'participant', NOW())`,
			id, verifiedAccount(t, db)).Error)
	}
	return id
}

// verifiedAccount commits an account with its email verified; removeEvent deletes it once it is
// registered, and its own cleanup when it is not.
func verifiedAccount(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, email, email_verified_at) VALUES (?, 'Participant', ?, NOW())`,
		id, id.String()+"@example.com").Error)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM users WHERE id = ? AND NOT EXISTS (SELECT 1 FROM event_participants WHERE user_id = ?)`, id, id)
	})
	return id
}

// registerRequest runs POST /events/{id}/register with the session of userID. It does not use t,
// so it can run in a goroutine.
func registerRequest(h *EventHandler, eventID, userID uuid.UUID) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	c.Set("user_id", userID.String())
	h.RegisterParticipant(c)
	return w
}

// capacityEditRequest runs PATCH /events/{id} with a new capacity. It does not use t either.
func capacityEditRequest(h *EventHandler, eventID uuid.UUID, capacity int) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]interface{}{"max_participants": capacity})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPatch, "/test", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "event_id", Value: eventID.String()}}
	h.UpdateEvent(c)
	return w
}

type storedCapacity struct {
	Capacity   int
	Registered int
}

func capacityOf(t *testing.T, db *gorm.DB, eventID uuid.UUID) storedCapacity {
	t.Helper()
	var s storedCapacity
	require.NoError(t, db.Raw(`SELECT e.max_participants AS capacity,
		(SELECT count(*) FROM event_participants ep WHERE ep.event_id = e.id AND ep.user_id <> e.author_id) AS registered
		FROM events e WHERE e.id = ?`, eventID).Scan(&s).Error)
	return s
}

// holdEventRow starts, on a connection of its own, a transaction that locks the event row the way a
// registration or an edit in progress does, runs statement in it and keeps it open. The caller
// commits it.
func holdEventRow(t *testing.T, eventID uuid.UUID, statement string, args ...interface{}) *gorm.DB {
	t.Helper()
	tx := committedDB(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	require.NoError(t, tx.Exec(`SELECT 1 FROM events WHERE id = ? FOR UPDATE`, eventID).Error)
	require.NoError(t, tx.Exec(statement, args...).Error)
	return tx
}

// The registration and the edit of the capacity are ordered per event: the capacity is never
// exceeded and never left below the registered participants (#752).
func TestCapacityAgainstConcurrentRegistrationsAndEdits(t *testing.T) {
	t.Run("[GAR-12][EVE-E10] a registration committed after the edit counted the participants makes the edit answer 400 MAX_PARTICIPANTS_BELOW_REGISTERED counting it, and the capacity stays", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 3, 1)
		late := verifiedAccount(t, db)
		other := capacityHandler(committedDB(t), nil)
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			w := registerRequest(other, id, late)
			require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		}

		w := capacityEditRequest(capacityHandler(db, users), id, 1)

		require.Nil(t, users.afterCount, "the registration ran between the count and the write")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_BELOW_REGISTERED", resp["code"])
		assert.Equal(t, float64(2), resp["current_count"])
		assert.Equal(t, storedCapacity{Capacity: 3, Registered: 2}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][EVE-E10] an edit that lowers the capacity waits for a registration in progress and, once it commits, is refused and writes nothing", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 3, 1)
		registration := holdEventRow(t, id,
			`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'participant', NOW())`, id, verifiedAccount(t, db))

		done := make(chan struct{})
		var w *httptest.ResponseRecorder
		go func() {
			defer close(done)
			w = capacityEditRequest(capacityHandler(db, nil), id, 1)
		}()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", done), "the edit waits for the event row")
		require.NoError(t, registration.Commit().Error)
		<-done

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_BELOW_REGISTERED", resp["code"])
		assert.Equal(t, float64(2), resp["current_count"])
		assert.Equal(t, storedCapacity{Capacity: 3, Registered: 2}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][INS-E6] another registration that takes the last place after this one counted makes it answer 400 MAX_PARTICIPANTS_REACHED", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 2, 1)
		ana, bea := verifiedAccount(t, db), verifiedAccount(t, db)
		other := capacityHandler(committedDB(t), nil)
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			w := registerRequest(other, id, bea)
			require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		}

		w := registerRequest(capacityHandler(db, users), id, ana)

		require.Nil(t, users.afterCount, "the other registration ran between the count and the write")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
		assert.Equal(t, float64(2), resp["current_count"])
		assert.Equal(t, float64(2), resp["max_participants"])
		assert.Equal(t, storedCapacity{Capacity: 2, Registered: 2}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][INS-E6] the author lowering the capacity after the registration counted makes it answer 400 MAX_PARTICIPANTS_REACHED with the new capacity", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 3, 1)
		ana := verifiedAccount(t, db)
		other := capacityHandler(committedDB(t), nil)
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			w := capacityEditRequest(other, id, 1)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		}

		w := registerRequest(capacityHandler(db, users), id, ana)

		require.Nil(t, users.afterCount, "the edit ran between the count and the write")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
		assert.Equal(t, float64(1), resp["current_count"])
		assert.Equal(t, float64(1), resp["max_participants"])
		assert.Equal(t, storedCapacity{Capacity: 1, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][INS-E6] a registration waits for an edit of the capacity in progress and, once it commits, is refused", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 3, 1)
		ana := verifiedAccount(t, db)
		edit := holdEventRow(t, id, `UPDATE events SET max_participants = 1 WHERE id = ?`, id)

		done := make(chan struct{})
		var w *httptest.ResponseRecorder
		go func() {
			defer close(done)
			w = registerRequest(capacityHandler(db, nil), id, ana)
		}()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", done), "the registration waits for the event row")
		require.NoError(t, edit.Commit().Error)
		<-done

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
		assert.Equal(t, float64(1), resp["max_participants"])
		assert.Equal(t, storedCapacity{Capacity: 1, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][INV-10][INS-E6] ten simultaneous registrations against a capacity of one register exactly one, and the others answer 400 MAX_PARTICIPANTS_REACHED", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 1, 0)
		h := capacityHandler(db, nil)
		accounts := make([]uuid.UUID, 10)
		for i := range accounts {
			accounts[i] = verifiedAccount(t, db)
		}

		start := make(chan struct{})
		answers := make([]*httptest.ResponseRecorder, len(accounts))
		var wg sync.WaitGroup
		for i, account := range accounts {
			wg.Add(1)
			go func(i int, account uuid.UUID) {
				defer wg.Done()
				<-start
				answers[i] = registerRequest(h, id, account)
			}(i, account)
		}
		close(start)
		wg.Wait()

		created := 0
		for _, w := range answers {
			if w.Code == http.StatusCreated {
				created++
				continue
			}
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			resp := jsonBody(t, w)
			assert.Equal(t, "MAX_PARTICIPANTS_REACHED", resp["code"])
			assert.Equal(t, float64(1), resp["max_participants"])
		}
		assert.Equal(t, 1, created, "exactly one registration is saved")
		assert.Equal(t, storedCapacity{Capacity: 1, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-12][INS-E5] the same account registered by another request after this one checked is answered 409 ALREADY_REGISTERED, not a full event", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 1, 0)
		ana := verifiedAccount(t, db)
		other := capacityHandler(committedDB(t), nil)
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			w := registerRequest(other, id, ana)
			require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		}

		w := registerRequest(capacityHandler(db, users), id, ana)

		require.Nil(t, users.afterCount, "the other registration ran between the count and the write")
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		assert.Equal(t, "ALREADY_REGISTERED", jsonBody(t, w)["code"])
		assert.Equal(t, storedCapacity{Capacity: 1, Registered: 1}, capacityOf(t, db, id))
	})
}
