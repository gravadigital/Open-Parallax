//go:build integration
// +build integration

package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pausedAndStage reads the pause and the stage of the event as committed.
func pausedAndStage(t *testing.T, eventID uuid.UUID) (bool, string) {
	t.Helper()
	var row struct {
		IsPaused bool
		Stage    string
	}
	require.NoError(t, committedDB(t).Raw(`SELECT is_paused, stage FROM events WHERE id = ?`, eventID).Scan(&row).Error)
	return row.IsPaused, row.Stage
}

// A registration in progress is ordered with the author pausing the event or opening the voting:
// it is never saved after either of them (#758).
func TestRegistrationAgainstPauseAndStageChange(t *testing.T) {
	t.Run("[GAR-25][INS-E3] the author pausing the event after the registration checked it makes the registration answer 403 EVENT_PAUSED, and nothing is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 5, 1)
		ana := verifiedAccount(t, db)
		other := postgres.NewPostgresEventRepository(committedDB(t))
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() { require.NoError(t, other.PauseEvent(id.String(), true)) }

		w := registerRequest(capacityHandler(db, users), id, ana)

		require.Nil(t, users.afterCount, "the pause ran between the checks and the write")
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "EVENT_PAUSED", jsonBody(t, w)["code"])
		assert.Equal(t, storedCapacity{Capacity: 5, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-25][INS-E2] the event moved to voting after the registration checked it makes the registration answer 400 INVALID_REGISTRATION_STAGE with the new stage, and nothing is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 5, 1)
		ana := verifiedAccount(t, db)
		other := postgres.NewPostgresEventRepository(committedDB(t))
		users := &countHookUserRepo{UserRepository: postgres.NewPostgresUserRepository(db)}
		users.afterCount = func() {
			require.NoError(t, other.UpdateStageWithEstimatedDate(id.String(), event.StageVoting, nil))
		}

		w := registerRequest(capacityHandler(db, users), id, ana)

		require.Nil(t, users.afterCount, "the stage change ran between the checks and the write")
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "INVALID_REGISTRATION_STAGE", resp["code"])
		assert.Equal(t, "voting", resp["current_stage"])
		assert.Equal(t, storedCapacity{Capacity: 5, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-25][INS-E3] a registration waits for a pause in progress and, once it commits, answers 403 EVENT_PAUSED", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 5, 1)
		ana := verifiedAccount(t, db)
		pause := holdEventRow(t, id, `UPDATE events SET is_paused = true WHERE id = ?`, id)

		done := make(chan struct{})
		var w *httptest.ResponseRecorder
		go func() {
			defer close(done)
			w = registerRequest(capacityHandler(db, nil), id, ana)
		}()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", done), "the registration waits for the event row")
		require.NoError(t, pause.Commit().Error)
		<-done

		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
		assert.Equal(t, "EVENT_PAUSED", jsonBody(t, w)["code"])
		assert.Equal(t, storedCapacity{Capacity: 5, Registered: 1}, capacityOf(t, db, id))
	})

	t.Run("[GAR-25] pausing waits for a registration in progress under the event row's lock, and the registration is kept", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 5, 1)
		registration := holdEventRow(t, id,
			`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'participant', NOW())`, id, verifiedAccount(t, db))

		done := make(chan error, 1)
		go func() { done <- postgres.NewPostgresEventRepository(db).PauseEvent(id.String(), true) }()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", nil), "the pause waits for the event row")
		require.NoError(t, registration.Commit().Error)
		require.NoError(t, <-done)

		paused, _ := pausedAndStage(t, id)
		assert.True(t, paused)
		assert.Equal(t, storedCapacity{Capacity: 5, Registered: 2}, capacityOf(t, db, id))
	})

	t.Run("[GAR-25] opening the voting waits for a registration in progress under the event row's lock, and the registration is kept", func(t *testing.T) {
		db := committedDB(t)
		id := seedCapacityEvent(t, db, 5, 1)
		registration := holdEventRow(t, id,
			`INSERT INTO event_participants (event_id, user_id, role, joined_at) VALUES (?, ?, 'participant', NOW())`, id, verifiedAccount(t, db))
		date := time.Now().AddDate(0, 0, 7)
		cfg := &vote.VotingConfiguration{
			ID: uuid.New(), EventID: id, AttachmentsPerEvaluator: 2, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3,
			AdjustmentMagnitude: 3, MinEvaluationsPerFile: 2, NonEvaluatorSanction: vote.SanctionExclusion,
			NonEvaluatorPenalty: vote.DefaultNonEvaluatorPenaltyFor(1),
		}

		done := make(chan error, 1)
		go func() { done <- postgres.NewPostgresVotingSetupRepository(db).OpenVoting(id.String(), &date, cfg, nil) }()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", nil), "opening the voting waits for the event row")
		require.NoError(t, registration.Commit().Error)
		require.NoError(t, <-done)

		_, stage := pausedAndStage(t, id)
		assert.Equal(t, "voting", stage)
		assert.Equal(t, storedCapacity{Capacity: 5, Registered: 2}, capacityOf(t, db, id))
	})
}
