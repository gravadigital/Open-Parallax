//go:build integration
// +build integration

package postgres

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// insertNameTestUser creates an account named name, with or without its email verified, a password
// and no Google identity: the account someone registered with an email.
func insertNameTestUser(t *testing.T, db *gorm.DB, name string, verified bool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	var verifiedAt *time.Time
	if verified {
		now := time.Now()
		verifiedAt = &now
	}
	require.NoError(t, db.Exec(
		`INSERT INTO users (id, name, email, password_hash, email_verified_at) VALUES (?, ?, ?, 'hash', ?)`,
		id, name, id.String()+"@example.com", verifiedAt).Error)
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE id = ?`, id) })
	return id
}

type nameRow struct {
	Name        string
	NamePending bool
}

func readNameRow(t *testing.T, db *gorm.DB, id uuid.UUID) nameRow {
	t.Helper()
	var row nameRow
	require.NoError(t, db.Raw(`SELECT name, name_pending FROM users WHERE id = ?`, id).Scan(&row).Error)
	return row
}

func linkRemovedPassword(t *testing.T, db *gorm.DB, id uuid.UUID) bool {
	t.Helper()
	var removed bool
	require.NoError(t, db.Raw(`SELECT link_removed_password FROM users WHERE id = ?`, id).Scan(&removed).Error)
	return removed
}

// pendingAccount is an account linked to Google with its email unverified, so its name is to choose.
func pendingAccount(t *testing.T, db *gorm.DB, repo *PostgresUserRepository, name string) uuid.UUID {
	t.Helper()
	id := insertNameTestUser(t, db, name, false)
	link, err := repo.LinkGoogleIdentity(id, "g-"+uuid.NewString(), time.Now())
	require.NoError(t, err)
	require.True(t, link.NamePending)
	return id
}

func TestLinkGoogleIdentityLeavesTheNameToChoose(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[ACC-16][GAR-18] linking an account whose email was not verified leaves its name to choose in the same write", func(t *testing.T) {
		id := insertNameTestUser(t, db, "Ocupante "+uuid.NewString()[:8], false)

		link, err := repo.LinkGoogleIdentity(id, "g-"+uuid.NewString(), time.Now())
		require.NoError(t, err)
		assert.True(t, link.NamePending)
		assert.True(t, link.PasswordRemoved)
		assert.True(t, readNameRow(t, db, id).NamePending)
		assert.Nil(t, readVerificationRow(t, db, id).PasswordHash)

		user, err := repo.GetByID(id.String())
		require.NoError(t, err)
		assert.True(t, user.NamePending)
		assert.True(t, user.LinkRemovedPassword, "[ACC-12] the notice is still due after the name")
	})

	t.Run("[ACC-16][GAR-18] linking an account whose email was verified keeps its name", func(t *testing.T) {
		name := "Dueña " + uuid.NewString()[:8]
		id := insertNameTestUser(t, db, name, true)

		link, err := repo.LinkGoogleIdentity(id, "g-"+uuid.NewString(), time.Now())
		require.NoError(t, err)
		assert.False(t, link.NamePending)
		assert.Equal(t, nameRow{Name: name, NamePending: false}, readNameRow(t, db, id))
		assert.False(t, linkRemovedPassword(t, db, id), "the notice is shown on this same entry")
	})
}

func TestChoosePendingName(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[ACC-16] the owner chooses the name and has nothing left to choose", func(t *testing.T) {
		id := pendingAccount(t, db, repo, "Ocupante "+uuid.NewString()[:8])
		name := "Dueña " + uuid.NewString()[:8]

		require.NoError(t, repo.ChoosePendingName(id, name))
		assert.Equal(t, nameRow{Name: name, NamePending: false}, readNameRow(t, db, id))
		assert.False(t, linkRemovedPassword(t, db, id), "[ACC-12] the notice is no longer due")
	})

	t.Run("[ACC-16][ACC-11] the owner may keep the name the account had", func(t *testing.T) {
		name := "Ocupante " + uuid.NewString()[:8]
		id := pendingAccount(t, db, repo, name)

		require.NoError(t, repo.ChoosePendingName(id, name))
		assert.Equal(t, nameRow{Name: name, NamePending: false}, readNameRow(t, db, id))
	})

	t.Run("[ACC-11][ACC-E11] a name another account uses, also one with a password, is refused and the name stays to choose", func(t *testing.T) {
		previous := "Ocupante " + uuid.NewString()[:8]
		id := pendingAccount(t, db, repo, previous)
		taken := "Tomado " + uuid.NewString()[:8]
		insertNameTestUser(t, db, taken, false)

		assert.ErrorIs(t, repo.ChoosePendingName(id, taken), ErrUsernameAlreadyExists)
		assert.Equal(t, nameRow{Name: previous, NamePending: true}, readNameRow(t, db, id))
	})

	t.Run("[ACC-E30] an account with no name to choose keeps its name", func(t *testing.T) {
		name := "Ana " + uuid.NewString()[:8]
		id := insertNameTestUser(t, db, name, true)

		assert.ErrorIs(t, repo.ChoosePendingName(id, "Otra "+uuid.NewString()[:8]), ErrNameNotPending)
		assert.Equal(t, nameRow{Name: name, NamePending: false}, readNameRow(t, db, id))
	})

	t.Run("[ACC-E30] of two choices for the same account only the first is saved", func(t *testing.T) {
		id := pendingAccount(t, db, repo, "Ocupante "+uuid.NewString()[:8])
		first, second := "Primera "+uuid.NewString()[:8], "Segunda "+uuid.NewString()[:8]

		require.NoError(t, repo.ChoosePendingName(id, first))
		assert.ErrorIs(t, repo.ChoosePendingName(id, second), ErrNameNotPending)
		assert.Equal(t, first, readNameRow(t, db, id).Name)
	})

	t.Run("[GAR-26][ACC-E11] recovered accounts choosing the same name at the same time, and a Google registration with it, take it once", func(t *testing.T) {
		name := "Nombre " + uuid.NewString()[:8]
		t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE name = ?`, name) })
		ids := make([]uuid.UUID, 6)
		for i := range ids {
			ids[i] = pendingAccount(t, db, repo, "Ocupante "+uuid.NewString()[:8])
		}
		google := newGoogleAccount(uuid.NewString()+"@example.com", "g-"+uuid.NewString())
		google.Name = name

		errs := make([]error, len(ids)+1)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i, id := range ids {
			wg.Add(1)
			go func(i int, id uuid.UUID) {
				defer wg.Done()
				<-start
				errs[i] = repo.ChoosePendingName(id, name)
			}(i, id)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[len(ids)] = repo.Create(google)
		}()
		close(start)
		wg.Wait()

		took := 0
		for _, err := range errs {
			if err == nil {
				took++
				continue
			}
			assert.ErrorIs(t, err, ErrUsernameAlreadyExists)
		}
		assert.Equal(t, 1, took)
		var count int64
		require.NoError(t, db.Model(&participant.User{}).Where("name = ?", name).Count(&count).Error)
		assert.Equal(t, int64(1), count)
	})
}
