//go:build integration
// +build integration

package migrations

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func migration030(t *testing.T) Migration {
	t.Helper()
	for _, m := range GetMigrations() {
		if m.ID == "030" {
			return m
		}
	}
	t.Fatal("migration 030 is not registered")
	return Migration{}
}

type accountAfter030 struct {
	PasswordHash      *string
	EmailVerifiedAt   *time.Time
	SessionsValidFrom *time.Time
}

func readAccount030(t *testing.T, tx *gorm.DB, id uuid.UUID) accountAfter030 {
	t.Helper()
	var row accountAfter030
	require.NoError(t, tx.Raw(`SELECT password_hash, email_verified_at, sessions_valid_from FROM users WHERE id = ?`, id).Scan(&row).Error)
	return row
}

func TestMigration030_EmailVerificationOfExistingAccounts(t *testing.T) {
	setUp := func(t *testing.T) (tx *gorm.DB, google, password, passwordless uuid.UUID, eventID uuid.UUID) {
		tx = migratedTx(t)
		m := migration030(t)
		require.NoError(t, m.Down(tx)) // a database from before 030

		google, password, passwordless = uuid.New(), uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, google_id) VALUES (?, 'Google', ?, ?)`,
			google, google.String()+"@example.com", "g-"+google.String()).Error)
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, password_hash) VALUES (?, 'Password', ?, 'hash')`,
			password, password.String()+"@example.com").Error)
		// An account created by an event sign-up before #639: no password, no Google.
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Passwordless', ?)`,
			passwordless, passwordless.String()+"@example.com").Error)

		eventID = seedParticipationEvent(t, tx)
		for _, u := range []uuid.UUID{google, password, passwordless} {
			require.NoError(t, tx.Exec(`INSERT INTO event_participants (event_id, user_id, role) VALUES (?, ?, 'participant')`, eventID, u).Error)
		}
		require.NoError(t, m.Up(tx))
		return tx, google, password, passwordless, eventID
	}

	t.Run("[639-AC-01] accounts with a Google identity end verified, the others unverified, and no session stops being valid", func(t *testing.T) {
		tx, google, password, passwordless, _ := setUp(t)

		g := readAccount030(t, tx, google)
		require.NotNil(t, g.EmailVerifiedAt, "an account with Google is verified")
		assert.WithinDuration(t, time.Now(), *g.EmailVerifiedAt, time.Minute)
		assert.Nil(t, readAccount030(t, tx, password).EmailVerifiedAt)
		assert.Nil(t, readAccount030(t, tx, passwordless).EmailVerifiedAt)

		for _, id := range []uuid.UUID{google, password, passwordless} {
			assert.Nil(t, readAccount030(t, tx, id).SessionsValidFrom, "no existing session stops being valid")
		}
	})

	t.Run("[639-AC-02] passwordless accounts created by an event sign-up and every registration stay as they were", func(t *testing.T) {
		tx, google, password, passwordless, eventID := setUp(t)

		assert.Nil(t, readAccount030(t, tx, passwordless).PasswordHash, "the passwordless account keeps no password")
		var registered []uuid.UUID
		require.NoError(t, tx.Raw(`SELECT user_id FROM event_participants WHERE event_id = ? AND role = 'participant'`, eventID).Scan(&registered).Error)
		assert.ElementsMatch(t, []uuid.UUID{google, password, passwordless}, registered)
	})
}
