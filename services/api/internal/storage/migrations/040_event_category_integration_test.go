//go:build integration
// +build integration

package migrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration040_EventCategory(t *testing.T) {
	t.Run("[782-AC-01] events created before the migration get the category other and keep their cover color", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration040Down(tx)) // a database from before 040

		author, eventID := uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Author', ?)`,
			author, author.String()+"@example.com").Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link, cover_color)
			 VALUES (?, 'Evento previo', 'Descripción', ?, NOW() + INTERVAL '1 day', NOW() + INTERVAL '30 days', 'participation', ?, 'mint')`,
			eventID, author, eventID.String()).Error)

		require.NoError(t, migration040Up(tx))

		var row struct {
			Category   string
			CoverColor string
		}
		require.NoError(t, tx.Raw(`SELECT category, cover_color FROM events WHERE id = ?`, eventID).Scan(&row).Error)
		assert.Equal(t, "other", row.Category)
		assert.Equal(t, "mint", row.CoverColor)
	})

	t.Run("[EVE-E29] the database refuses a category outside the list", func(t *testing.T) {
		tx := migratedTx(t)
		eventID := insertEvent(t, tx, "1 day")

		require.NoError(t, tx.Exec(`UPDATE events SET category = 'science' WHERE id = ?`, eventID).Error)

		err := tx.Exec(`UPDATE events SET category = 'sports' WHERE id = ?`, eventID).Error
		require.Error(t, err)
		assert.Contains(t, err.Error(), "valid_category")
	})
}
