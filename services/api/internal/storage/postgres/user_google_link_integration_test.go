//go:build integration
// +build integration

package postgres

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/config"
)

func connectUserLinkTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Load()
	if testDB := os.Getenv("TEST_DB_NAME"); testDB != "" {
		cfg.DB.Name = testDB
	}
	db, err := Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db, nil))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

// insertLinkTestUser creates an account with the given password hash and Google identity (nil for none).
func insertLinkTestUser(t *testing.T, db *gorm.DB, passwordHash, googleID *string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, name, email, password_hash, google_id) VALUES (?, 'Test', ?, ?, ?)`,
		id, id.String()+"@example.com", passwordHash, googleID).Error)
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, id) })
	return id
}

type linkedRow struct {
	PasswordHash *string
	GoogleID     *string
}

func readLinkedRow(t *testing.T, db *gorm.DB, id uuid.UUID) linkedRow {
	t.Helper()
	var row linkedRow
	require.NoError(t, db.Raw(`SELECT password_hash, google_id FROM users WHERE id = ?`, id).Scan(&row).Error)
	return row
}

func TestLinkGoogleIdentity(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[ACC-04][GAR-18] linking an account with a password stores the identity and removes the password in one write", func(t *testing.T) {
		hash := "$2a$10$abcdefghijklmnopqrstuuJ0b8lG1v6kq3p3Zr6hN8fW0yR4nQ1yS"
		id := insertLinkTestUser(t, db, &hash, nil)
		sub := "g-" + uuid.NewString()

		link, err := repo.LinkGoogleIdentity(id, sub, time.Now())
		require.NoError(t, err)
		assert.True(t, link.PasswordRemoved)
		row := readLinkedRow(t, db, id)
		assert.Nil(t, row.PasswordHash)
		require.NotNil(t, row.GoogleID)
		assert.Equal(t, sub, *row.GoogleID)
	})

	t.Run("[ACC-04] linking an account without a password reports that no password was removed", func(t *testing.T) {
		id := insertLinkTestUser(t, db, nil, nil)
		sub := "g-" + uuid.NewString()

		link, err := repo.LinkGoogleIdentity(id, sub, time.Now())
		require.NoError(t, err)
		assert.False(t, link.PasswordRemoved)
		row := readLinkedRow(t, db, id)
		require.NotNil(t, row.GoogleID)
		assert.Equal(t, sub, *row.GoogleID)
	})

	t.Run("[GAR-18][ACC-E16] an account that already has another Google identity is not touched", func(t *testing.T) {
		hash := "$2a$10$abcdefghijklmnopqrstuuJ0b8lG1v6kq3p3Zr6hN8fW0yR4nQ1yS"
		original := "g-" + uuid.NewString()
		id := insertLinkTestUser(t, db, &hash, &original)

		_, err := repo.LinkGoogleIdentity(id, "g-"+uuid.NewString(), time.Now())
		assert.True(t, errors.Is(err, ErrGoogleIdentityAlreadyLinked), "got %v", err)
		row := readLinkedRow(t, db, id)
		require.NotNil(t, row.GoogleID)
		assert.Equal(t, original, *row.GoogleID)
		require.NotNil(t, row.PasswordHash, "a refused link changes nothing")
		assert.Equal(t, hash, *row.PasswordHash)
	})

	// Two first sign-ins with different Google identities and the same email reach the link at the
	// same time, each on its own connection, as two requests do: exactly one identity is linked.
	t.Run("[GAR-18][ACC-E16] of two simultaneous links with different identities only one is stored, the other is refused", func(t *testing.T) {
		hash := "$2a$10$abcdefghijklmnopqrstuuJ0b8lG1v6kq3p3Zr6hN8fW0yR4nQ1yS"
		id := insertLinkTestUser(t, db, &hash, nil)
		subs := []string{"g-" + uuid.NewString(), "g-" + uuid.NewString()}

		errs := make([]error, len(subs))
		removed := make([]GoogleLink, len(subs))
		var start, done sync.WaitGroup
		start.Add(1)
		for i := range subs {
			done.Add(1)
			go func(i int) {
				defer done.Done()
				start.Wait()
				removed[i], errs[i] = repo.LinkGoogleIdentity(id, subs[i], time.Now())
			}(i)
		}
		start.Done()
		done.Wait()

		winner := -1
		for i, err := range errs {
			switch {
			case err == nil:
				require.Equal(t, -1, winner, "only one link may succeed")
				winner = i
			case errors.Is(err, ErrGoogleIdentityAlreadyLinked):
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		require.NotEqual(t, -1, winner, "one link must succeed")
		assert.True(t, removed[winner].PasswordRemoved)
		row := readLinkedRow(t, db, id)
		require.NotNil(t, row.GoogleID)
		assert.Equal(t, subs[winner], *row.GoogleID)
		assert.Nil(t, row.PasswordHash)
	})
}
