//go:build integration
// +build integration

package migrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration031_RemovesGlobalOrganizerRole(t *testing.T) {
	t.Run("[642-AC-01] accounts with the organizer role become participant and keep their events, registrations, proposals and votes", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration031Down(tx)) // a database from before 031

		eventID, reviewer, assignmentID, proposals := seedVoteFixture(t, tx)
		require.NoError(t, insertVote(tx, eventID, reviewer, assignmentID, proposals[0], 1))
		require.NoError(t, insertVote(tx, eventID, reviewer, assignmentID, proposals[1], 2))
		var authorID, proposerID string
		require.NoError(t, tx.Raw(`SELECT author_id::text FROM events WHERE id = ?`, eventID).Scan(&authorID).Error)
		require.NoError(t, tx.Raw(`SELECT participant_id::text FROM attachments WHERE id = ?`, proposals[0]).Scan(&proposerID).Error)
		author, proposer := uuid.MustParse(authorID), uuid.MustParse(proposerID)
		require.NoError(t, tx.Exec(`INSERT INTO event_participants (event_id, user_id, role) VALUES (?, ?, 'participant')`, eventID, proposer).Error)

		organizers := []uuid.UUID{author, reviewer, proposer}
		for _, id := range organizers {
			require.NoError(t, tx.Exec(`UPDATE users SET role = 'organizer' WHERE id = ?`, id).Error)
		}
		admin := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Admin', ?, 'admin')`, admin, admin.String()+"@example.com").Error)

		require.NoError(t, migration031Up(tx))

		for _, id := range organizers {
			var role string
			require.NoError(t, tx.Raw(`SELECT role::text FROM users WHERE id = ?`, id).Scan(&role).Error)
			assert.Equal(t, "participant", role, "account %s", id)
		}
		var adminRole string
		require.NoError(t, tx.Raw(`SELECT role::text FROM users WHERE id = ?`, admin).Scan(&adminRole).Error)
		assert.Equal(t, "admin", adminRole, "an admin stays admin")

		assert.Equal(t, int64(1), count(t, tx, `SELECT count(*) FROM events WHERE id = ? AND author_id = ?`, eventID, author), "the event keeps its author")
		assert.Equal(t, int64(1), count(t, tx, `SELECT count(*) FROM event_participants WHERE event_id = ? AND user_id = ?`, eventID, proposer), "the registration is kept")
		assert.Equal(t, int64(1), count(t, tx, `SELECT count(*) FROM attachments WHERE id = ? AND participant_id = ?`, proposals[0], proposer), "the proposal is kept")
		assert.Equal(t, int64(2), count(t, tx, `SELECT count(*) FROM votes WHERE assignment_id = ? AND voter_id = ?`, assignmentID, reviewer), "the votes are kept")
	})

	t.Run("[642-AC-01] the database no longer accepts the organizer role", func(t *testing.T) {
		tx := migratedTx(t)
		id := uuid.New()

		tx.SavePoint("insert")
		assert.Error(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Org', ?, 'organizer')`, id, id.String()+"@example.com").Error)
		tx.RollbackTo("insert")

		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Ana', ?, 'participant')`, id, id.String()+"@example.com").Error)
		tx.SavePoint("update")
		assert.Error(t, tx.Exec(`UPDATE users SET role = 'organizer' WHERE id = ?`, id).Error)
		tx.RollbackTo("update")
	})
}
