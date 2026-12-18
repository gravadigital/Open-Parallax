//go:build integration
// +build integration

package main

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// stuckInResults creates an event that entered results without stored results, as publishing left
// them before #658: three evaluators with their assignments; the first `completed` of them sent
// their whole ranking.
func stuckInResults(t *testing.T, tx *gorm.DB, completed int) uuid.UUID {
	t.Helper()
	eventID, author := uuid.New(), uuid.New()
	require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Author', ?)`, author, author.String()+"@example.com").Error)
	require.NoError(t, tx.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
		 VALUES (?, ?, 'Test', ?, NOW(), NOW() + INTERVAL '30 days', 'participation', ?)`,
		eventID, "Stuck "+eventID.String(), author, eventID.String()).Error)

	participants, attachments := make([]uuid.UUID, 3), make([]uuid.UUID, 3)
	for i := range participants {
		participants[i], attachments[i] = uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Evaluator', ?)`, participants[i], participants[i].String()+"@example.com").Error)
		require.NoError(t, tx.Exec(`INSERT INTO event_participants (event_id, user_id, role) VALUES (?, ?, 'participant')`, eventID, participants[i]).Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO attachments (id, event_id, participant_id, filename, original_name, file_path, file_size, mime_type)
			 VALUES (?, ?, ?, ?, 'file.pdf', ?, 100, 'application/pdf')`,
			attachments[i], eventID, participants[i], attachments[i].String(), attachments[i].String()).Error)
	}
	assignments := make([]*vote.Assignment, 3)
	for i, p := range participants {
		assignments[i] = vote.NewAssignment(eventID, p, []uuid.UUID{attachments[(i+1)%3], attachments[(i+2)%3]})
	}
	config := vote.NewVotingConfiguration(eventID, 2)
	config.MinEvaluationsPerFile = 1
	deadline := time.Now().AddDate(0, 0, 14)
	require.NoError(t, postgres.NewPostgresVotingSetupRepository(tx).OpenVoting(eventID.String(), &deadline, config, assignments))

	for _, a := range assignments[:completed] {
		var votes []*vote.Vote
		for pos, id := range a.GetAttachmentUUIDs() {
			votes = append(votes, &vote.Vote{ID: uuid.New(), EventID: eventID, AssignmentID: a.ID, VoterID: a.ParticipantID, AttachmentID: id, RankPosition: pos + 1})
		}
		_, err := postgres.NewPostgresVoteRepository(tx).ReplaceAssignmentVotes(a.ID.String(), votes)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, eventID).Error)
	return eventID
}

func TestStartupRepairsEventsStuckInResults(t *testing.T) {
	t.Run("[658-AC-01] when the api starts it repairs the events in results without results, and notifies nobody", func(t *testing.T) {
		cfg := config.Load()
		if testDB := os.Getenv("TEST_DB_NAME"); testDB != "" {
			cfg.DB.Name = testDB
		}
		db, err := postgres.Connect(cfg)
		require.NoError(t, err)
		require.NoError(t, postgres.AutoMigrate(db, nil))
		tx := db.Begin()
		t.Cleanup(func() {
			tx.Rollback()
			if sqlDB, err := db.DB(); err == nil {
				sqlDB.Close()
			}
		})
		withRanking := stuckInResults(t, tx, 1)
		withoutRanking := stuckInResults(t, tx, 0)

		require.NoError(t, prepareDatabase(tx, nil))

		state := func(id uuid.UUID) (stage string, results, notified int) {
			require.NoError(t, tx.Raw(`SELECT stage FROM events WHERE id = ?`, id).Scan(&stage).Error)
			require.NoError(t, tx.Raw(`SELECT count(*) FROM voting_results WHERE event_id = ?`, id).Scan(&results).Error)
			require.NoError(t, tx.Raw(`SELECT count(*) FROM notifications WHERE event_id = ? AND type = 'stage_changed'`, id).Scan(&notified).Error)
			return
		}
		stage, results, notified := state(withRanking)
		assert.Equal(t, "results", stage)
		assert.Equal(t, 1, results, "its results are calculated and stored")
		assert.Zero(t, notified)

		stage, results, notified = state(withoutRanking)
		assert.Equal(t, "voting", stage, "without a completed ranking it goes back to voting")
		assert.Zero(t, results)
		assert.Zero(t, notified)
	})
}
