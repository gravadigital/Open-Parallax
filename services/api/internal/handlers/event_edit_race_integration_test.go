//go:build integration
// +build integration

package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// interleavedEventRepo is the real event repository with a hook that runs once, right after the
// first GetByID returns: the moment the edit has read the event and not written it yet.
type interleavedEventRepo struct {
	postgres.EventRepository
	afterRead func()
}

func (r *interleavedEventRepo) GetByID(id string) (*event.Event, error) {
	evt, err := r.EventRepository.GetByID(id)
	if hook := r.afterRead; hook != nil {
		r.afterRead = nil
		hook()
	}
	return evt, err
}

type editedEvent struct {
	Name                          string
	Stage                         string
	IsPaused                      bool
	IsCancelled                   bool
	CoverColor                    string
	Category                      string
	ParticipationEstimatedEndDate string
}

func storedEvent(t *testing.T, db *gorm.DB, id uuid.UUID) editedEvent {
	t.Helper()
	var e editedEvent
	require.NoError(t, db.Raw(`SELECT name, stage, COALESCE(is_paused, false) AS is_paused,
		COALESCE(is_cancelled, false) AS is_cancelled, cover_color, category,
		to_char(participation_estimated_end_date, 'YYYY-MM-DD') AS participation_estimated_end_date
		FROM events WHERE id = ?`, id).Scan(&e).Error)
	return e
}

// seedParticipationEvent commits an event in participation with its estimated close set.
func seedParticipationEvent(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	id, author := uuid.New(), uuid.New()
	require.NoError(t, db.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Author', ?)`, author, author.String()+"@example.com").Error)
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link,
			participation_estimated_end_date, cover_color)
		 VALUES (?, ?, 'Edit race description', ?, NOW(), NOW() + INTERVAL '30 days', 'participation', ?,
			CURRENT_DATE + 7, 'lavender')`,
		id, "Edit race "+id.String(), author, id.String()).Error)
	t.Cleanup(func() { removeEvent(t, db, id) })
	return id
}

// editWhile runs PATCH /events/{id} with body and, between the edit's read of the event and its
// write, commits concurrent on another connection.
func editWhile(t *testing.T, db *gorm.DB, id uuid.UUID, body map[string]interface{}, concurrent func(other postgres.EventRepository)) map[string]interface{} {
	t.Helper()
	other := postgres.NewPostgresEventRepository(committedDB(t))
	repo := &interleavedEventRepo{
		EventRepository: postgres.NewPostgresEventRepository(db),
		afterRead:       func() { concurrent(other) },
	}
	h := NewEventHandler(repo, postgres.NewPostgresUserRepository(db), postgres.NewPostgresAttachmentRepository(db),
		postgres.NewPostgresVoteRepository(db), postgres.NewPostgresVotingSetupRepository(db), nil, nil, &config.Config{}, nil)

	w := performRequest(t, http.MethodPatch, h.UpdateEvent, gin.Params{{Key: "event_id", Value: id.String()}}, "", body)
	require.Nil(t, repo.afterRead, "the concurrent change ran")
	resp := jsonBody(t, w)
	resp["status"] = w.Code
	return resp
}

// The edit writes only the fields it edits: a cancellation, a pause, a stage change or a new close
// committed while it was in progress stays as it was committed (#748).
func TestEditEventAgainstConcurrentChanges(t *testing.T) {
	t.Run("[EVE-10][EVE-05] a cancellation committed while the event is being edited stays, and the edit is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)

		resp := editWhile(t, db, id, map[string]interface{}{"name": "Edited " + id.String()}, func(other postgres.EventRepository) {
			require.NoError(t, other.CancelEvent(id.String()))
		})

		require.Equal(t, http.StatusOK, resp["status"], resp)
		stored := storedEvent(t, db, id)
		assert.True(t, stored.IsCancelled, "the cancellation is not undone")
		assert.Equal(t, "Edited "+id.String(), stored.Name)
	})

	t.Run("[EVE-09][EVE-05] a pause committed while the event is being edited stays, and the edit is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)

		resp := editWhile(t, db, id, map[string]interface{}{"description": "A description edited during a pause"}, func(other postgres.EventRepository) {
			require.NoError(t, other.PauseEvent(id.String(), true))
		})

		require.Equal(t, http.StatusOK, resp["status"], resp)
		stored := storedEvent(t, db, id)
		assert.True(t, stored.IsPaused, "the pause is not undone")
	})

	t.Run("[EVE-08][EVE-05] a close postponed while the event is being edited stays, and the edit is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)
		postponed := time.Now().UTC().AddDate(0, 0, 21).Truncate(24 * time.Hour)

		resp := editWhile(t, db, id, map[string]interface{}{"organizer": "Edited organizer"}, func(other postgres.EventRepository) {
			require.NoError(t, other.UpdateEstimatedEndDate(id.String(), event.StageParticipation, postponed))
		})

		require.Equal(t, http.StatusOK, resp["status"], resp)
		assert.Equal(t, postponed.Format("2006-01-02"), storedEvent(t, db, id).ParticipationEstimatedEndDate, "the new close is not undone")
	})

	t.Run("[EVE-06][EVE-05] a stage change committed while only the cover color is edited stays, and the color is saved", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)
		closes := time.Now().UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)

		resp := editWhile(t, db, id, map[string]interface{}{"cover_color": "peach"}, func(other postgres.EventRepository) {
			require.NoError(t, other.UpdateStageWithEstimatedDate(id.String(), event.StageVoting, &closes))
		})

		require.Equal(t, http.StatusOK, resp["status"], resp)
		stored := storedEvent(t, db, id)
		assert.Equal(t, "voting", stored.Stage, "the stage change is not undone")
		assert.Equal(t, "peach", stored.CoverColor)
	})

	t.Run("[EVE-06][EVE-E9] editing the data of an event that left participation while it was being edited answers 409 INVALID_UPDATE_STAGE and changes nothing", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)
		before := storedEvent(t, db, id)
		closes := time.Now().UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)

		resp := editWhile(t, db, id, map[string]interface{}{"name": "Edited " + id.String(), "cover_color": "peach"}, func(other postgres.EventRepository) {
			require.NoError(t, other.UpdateStageWithEstimatedDate(id.String(), event.StageVoting, &closes))
		})

		require.Equal(t, http.StatusConflict, resp["status"], resp)
		assert.Equal(t, "INVALID_UPDATE_STAGE", resp["code"])
		assert.Equal(t, "voting", resp["current_stage"])
		stored := storedEvent(t, db, id)
		assert.Equal(t, "voting", stored.Stage, "the stage change is not undone")
		assert.Equal(t, before.Name, stored.Name)
		assert.Equal(t, before.CoverColor, stored.CoverColor)
	})

	t.Run("[EVE-06][EVE-E9] editing the category of an event that left participation while it was being edited answers 409 INVALID_UPDATE_STAGE and changes nothing", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)
		closes := time.Now().UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)

		resp := editWhile(t, db, id, map[string]interface{}{"category": "science"}, func(other postgres.EventRepository) {
			require.NoError(t, other.UpdateStageWithEstimatedDate(id.String(), event.StageVoting, &closes))
		})

		require.Equal(t, http.StatusConflict, resp["status"], resp)
		assert.Equal(t, "INVALID_UPDATE_STAGE", resp["code"])
		stored := storedEvent(t, db, id)
		assert.Equal(t, "voting", stored.Stage)
		assert.Equal(t, "other", stored.Category, "the category is not written")
	})

	t.Run("[EVE-06][EVE-E9] an edit of the data waits for a stage change in progress and, once it commits, is refused and writes nothing", func(t *testing.T) {
		db := committedDB(t)
		id := seedParticipationEvent(t, db)
		before := storedEvent(t, db, id)

		// The stage change holds the event row, uncommitted, while the edit starts.
		stageChange := committedDB(t).Begin()
		t.Cleanup(func() { stageChange.Rollback() })
		require.NoError(t, stageChange.Exec(`UPDATE events SET stage = 'voting' WHERE id = ?`, id).Error)

		name := "Edited " + id.String()
		edited := make(chan error, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err := postgres.NewPostgresEventRepository(db).UpdateDetails(id.String(), postgres.EventChanges{Name: &name})
			edited <- err
		}()
		require.True(t, waitUntilBlocked(t, db, "SELECT stage FROM events", done), "the edit waits for the event row")
		require.NoError(t, stageChange.Commit().Error)
		<-done

		var notEditable *postgres.EventDataNotEditableError
		require.True(t, errors.As(<-edited, &notEditable))
		assert.Equal(t, event.StageVoting, notEditable.Stage)
		stored := storedEvent(t, db, id)
		assert.Equal(t, "voting", stored.Stage)
		assert.Equal(t, before.Name, stored.Name, "the data is not written")
	})
}
