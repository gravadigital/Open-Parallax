//go:build integration
// +build integration

package migrations

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration033_KeepsTheMomentOfTheLastRecoveryRequest(t *testing.T) {
	t.Run("[GAR-24] a link pending at the deploy gets the moment of its request back from its expiry; an account without a link has none", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration033Down(tx)) // a database from before 033

		expiresAt := time.Now().Add(30 * time.Minute).Truncate(time.Microsecond)
		pending := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role, password_reset_token_hash, password_reset_expires_at)
			VALUES (?, 'Ana', ?, 'participant', repeat('a', 64), ?)`, pending, pending.String()+"@example.com", expiresAt).Error)
		other := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Bea', ?, 'participant')`, other, other.String()+"@example.com").Error)

		require.NoError(t, migration033Up(tx))

		var rows []struct {
			ID                       uuid.UUID
			PasswordResetRequestedAt *time.Time
		}
		require.NoError(t, tx.Raw(`SELECT id, password_reset_requested_at FROM users WHERE id IN (?, ?)`, pending, other).Scan(&rows).Error)
		require.Len(t, rows, 2)
		for _, r := range rows {
			if r.ID == pending {
				require.NotNil(t, r.PasswordResetRequestedAt)
				assert.True(t, expiresAt.Add(-time.Hour).Equal(*r.PasswordResetRequestedAt), "1 hour before its expiry (CRED-03)")
			} else {
				assert.Nil(t, r.PasswordResetRequestedAt)
			}
		}
		assert.Equal(t, int64(1), count(t, tx, `SELECT count(*) FROM users WHERE id = ? AND password_reset_token_hash IS NOT NULL`, pending), "the pending link keeps working")
	})
}
