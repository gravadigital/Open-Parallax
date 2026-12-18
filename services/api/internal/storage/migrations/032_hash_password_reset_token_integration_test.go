//go:build integration
// +build integration

package migrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration032_HashesPasswordResetToken(t *testing.T) {
	t.Run("[651-AC-01] the reset links pending at the deploy stop working and the column holds hashes from then on", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration032Down(tx)) // a database from before 032

		pending := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role, password_reset_token, password_reset_expires_at)
			VALUES (?, 'Ana', ?, 'participant', repeat('a', 64), NOW() + interval '30 minutes')`, pending, pending.String()+"@example.com").Error)
		other := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Bea', ?, 'participant')`, other, other.String()+"@example.com").Error)

		require.NoError(t, migration032Up(tx))

		assert.Equal(t, int64(0), count(t, tx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'password_reset_token'`), "the column in clear is gone")
		assert.Equal(t, int64(1), count(t, tx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'password_reset_token_hash'`), "the hash column exists")
		assert.Equal(t, int64(0), count(t, tx, `SELECT count(*) FROM users WHERE password_reset_token_hash IS NOT NULL OR password_reset_expires_at IS NOT NULL`), "no pending link survives the deploy")
		assert.Equal(t, int64(2), count(t, tx, `SELECT count(*) FROM users WHERE id IN (?, ?)`, pending, other), "the accounts are kept")

		tx.SavePoint("dup")
		require.NoError(t, tx.Exec(`UPDATE users SET password_reset_token_hash = repeat('b', 64) WHERE id = ?`, pending).Error)
		assert.Error(t, tx.Exec(`UPDATE users SET password_reset_token_hash = repeat('b', 64) WHERE id = ?`, other).Error, "the hash stays unique (GAR-10)")
		tx.RollbackTo("dup")
	})
}
