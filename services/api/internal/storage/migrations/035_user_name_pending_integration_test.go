//go:build integration
// +build integration

package migrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration035_AccountsAtTheDeployKeepTheirName(t *testing.T) {
	t.Run("[719-AC-01] an account already linked to Google at the deploy keeps its name and has none to choose", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration035Down(tx)) // a database from before 035

		linked := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role, google_id, email_verified_at, sessions_valid_from)
			VALUES (?, 'Ocupante', ?, 'participant', ?, NOW(), NOW())`, linked, linked.String()+"@example.com", "google-"+linked.String()).Error)

		require.NoError(t, migration035Up(tx))

		var row struct {
			Name        string
			NamePending bool
		}
		require.NoError(t, tx.Raw(`SELECT name, name_pending FROM users WHERE id = ?`, linked).Scan(&row).Error)
		assert.Equal(t, "Ocupante", row.Name)
		assert.False(t, row.NamePending)
	})
}
