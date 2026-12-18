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

// newGoogleAccount is the account the Google register creates: no password, a Google identity and
// the email verified (ACC-15).
func newGoogleAccount(email, googleID string) *participant.User {
	gid := googleID
	now := time.Now()
	return &participant.User{Name: "Google " + uuid.NewString()[:8], Email: email, GoogleID: &gid,
		Role: participant.RoleParticipant, EmailVerifiedAt: &now}
}

// createAllAtOnce runs every create at the same time and returns their errors.
func createAllAtOnce(repo *PostgresUserRepository, users []*participant.User) []error {
	errs := make([]error, len(users))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, u := range users {
		wg.Add(1)
		go func(i int, u *participant.User) {
			defer wg.Done()
			<-start
			errs[i] = repo.Create(u)
		}(i, u)
	}
	close(start)
	wg.Wait()
	return errs
}

// createWhileAnotherIsSaved inserts saved in a transaction that is still open while Create(user)
// runs: the check before the insert does not see it, the insert waits on the unique index, and the
// transaction commits once the insert is waiting. It returns what Create answered.
func createWhileAnotherIsSaved(t *testing.T, db *gorm.DB, repo *PostgresUserRepository, saved, user *participant.User) error {
	t.Helper()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, tx.Create(saved).Error)
	done := make(chan error, 1)
	go func() { done <- repo.Create(user) }()
	// Wait until the insert of Create is blocked on the open transaction.
	require.Eventually(t, func() bool {
		var waiting int64
		db.Raw(`SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE 'INSERT INTO "users"%'`).Scan(&waiting)
		return waiting > 0
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit().Error)
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Create did not return after the other registration committed")
		return nil
	}
}

func TestCreateGoogleAccountThatAlreadyExists(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)
	cleanup := func(t *testing.T, email string, googleIDs ...string) {
		t.Cleanup(func() {
			db.Exec(`DELETE FROM users WHERE email = ?`, email)
			for _, g := range googleIDs {
				db.Exec(`DELETE FROM users WHERE google_id = ?`, g)
			}
		})
	}

	t.Run("[ACC-E15] an email that already has an account with a password is refused as an existing email, and nothing is created", func(t *testing.T) {
		email := uuid.NewString() + "@example.com"
		googleID := "g-" + uuid.NewString()
		cleanup(t, email, googleID)
		owner := &participant.User{Name: "Ana", Email: email, Role: participant.RoleParticipant}
		require.NoError(t, owner.SetPassword("password-123"))
		require.NoError(t, repo.CreateWithEmailVerification(owner, nil, nil))

		assert.ErrorIs(t, repo.Create(newGoogleAccount(email, googleID)), ErrEmailAlreadyExists)
		var count int64
		require.NoError(t, db.Raw(`SELECT COUNT(*) FROM users WHERE google_id = ?`, googleID).Scan(&count).Error)
		assert.Zero(t, count)
	})

	t.Run("[ACC-E15][GAR-10] a Google registration that passes the check while another registration of the same email is being saved is refused as an existing email", func(t *testing.T) {
		email := uuid.NewString() + "@example.com"
		first := "g-" + uuid.NewString()
		second := "g-" + uuid.NewString()
		cleanup(t, email, first, second)
		err := createWhileAnotherIsSaved(t, db, repo, newGoogleAccount(email, first), newGoogleAccount(email, second))
		assert.ErrorIs(t, err, ErrEmailAlreadyExists)
	})

	t.Run("[ACC-E15][GAR-10] the same identity and email registered twice at the same time is refused as an existing email: the email goes first", func(t *testing.T) {
		email := uuid.NewString() + "@example.com"
		googleID := "g-" + uuid.NewString()
		cleanup(t, email, googleID)
		err := createWhileAnotherIsSaved(t, db, repo, newGoogleAccount(email, googleID), newGoogleAccount(email, googleID))
		assert.ErrorIs(t, err, ErrEmailAlreadyExists)
	})

	t.Run("[ACC-E15][GAR-10] simultaneous Google registrations of the same email create one account; the others are refused as an existing email", func(t *testing.T) {
		email := uuid.NewString() + "@example.com"
		sameIdentity := "g-" + uuid.NewString()
		other := "g-" + uuid.NewString()
		cleanup(t, email, sameIdentity, other)
		users := []*participant.User{
			newGoogleAccount(email, sameIdentity), newGoogleAccount(email, sameIdentity),
			newGoogleAccount(email, sameIdentity), newGoogleAccount(email, other),
		}
		created := 0
		for _, err := range createAllAtOnce(repo, users) {
			if err == nil {
				created++
			} else {
				assert.ErrorIs(t, err, ErrEmailAlreadyExists)
			}
		}
		assert.Equal(t, 1, created)
	})

	t.Run("[ACC-E29] an identity that already has an account with another email is refused as an existing identity, and nothing is created", func(t *testing.T) {
		first := uuid.NewString() + "@example.com"
		second := uuid.NewString() + "@example.com"
		googleID := "g-" + uuid.NewString()
		cleanup(t, first, googleID)
		cleanup(t, second)
		require.NoError(t, repo.Create(newGoogleAccount(first, googleID)))

		err := repo.Create(newGoogleAccount(second, googleID))
		assert.ErrorIs(t, err, ErrGoogleIdentityAlreadyExists)
		var count int64
		require.NoError(t, db.Raw(`SELECT COUNT(*) FROM users WHERE email = ?`, second).Scan(&count).Error)
		assert.Zero(t, count)
	})

	t.Run("[ACC-E29][GAR-10] a Google registration that passes the check while another account with the same identity and another email is being saved is refused as an existing identity", func(t *testing.T) {
		googleID := "g-" + uuid.NewString()
		first := uuid.NewString() + "@example.com"
		second := uuid.NewString() + "@example.com"
		cleanup(t, first, googleID)
		cleanup(t, second)
		err := createWhileAnotherIsSaved(t, db, repo, newGoogleAccount(first, googleID), newGoogleAccount(second, googleID))
		assert.ErrorIs(t, err, ErrGoogleIdentityAlreadyExists)
	})

	t.Run("[ACC-E29][GAR-10] simultaneous Google registrations of the same identity with different emails create one account; the others are refused as an existing identity", func(t *testing.T) {
		googleID := "g-" + uuid.NewString()
		const n = 4
		users := make([]*participant.User, n)
		for i := range users {
			email := uuid.NewString() + "@example.com"
			cleanup(t, email, googleID)
			users[i] = newGoogleAccount(email, googleID)
		}
		created := 0
		for _, err := range createAllAtOnce(repo, users) {
			if err == nil {
				created++
			} else {
				assert.ErrorIs(t, err, ErrGoogleIdentityAlreadyExists)
			}
		}
		assert.Equal(t, 1, created)
	})
}

func TestCreateGoogleAccountsWithTheSameName(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[ACC-11][ACC-E11][GAR-26] simultaneous Google registrations with the same name create one account; the others are refused as a name in use", func(t *testing.T) {
		name := "Nombre " + uuid.NewString()[:8]
		t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE name = ?`, name) })
		users := make([]*participant.User, 8)
		for i := range users {
			users[i] = newGoogleAccount(uuid.NewString()+"@example.com", "g-"+uuid.NewString())
			users[i].Name = name
		}

		errs := createAllAtOnce(repo, users)

		created := 0
		for _, err := range errs {
			if err == nil {
				created++
				continue
			}
			assert.ErrorIs(t, err, ErrUsernameAlreadyExists)
		}
		assert.Equal(t, 1, created)
		var count int64
		require.NoError(t, db.Raw(`SELECT COUNT(*) FROM users WHERE name = ?`, name).Scan(&count).Error)
		assert.Equal(t, int64(1), count)
	})

	t.Run("[ACC-11] accounts with a password may share a name, but a Google registration with it is refused", func(t *testing.T) {
		name := "Nombre " + uuid.NewString()[:8]
		t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE name = ?`, name) })
		for i := 0; i < 2; i++ {
			u := &participant.User{Name: name, Email: uuid.NewString() + "@example.com", Role: participant.RoleParticipant}
			require.NoError(t, u.SetPassword("password-123"))
			require.NoError(t, repo.CreateWithEmailVerification(u, nil, nil))
		}
		google := newGoogleAccount(uuid.NewString()+"@example.com", "g-"+uuid.NewString())
		google.Name = name
		assert.ErrorIs(t, repo.Create(google), ErrUsernameAlreadyExists)
	})
}
