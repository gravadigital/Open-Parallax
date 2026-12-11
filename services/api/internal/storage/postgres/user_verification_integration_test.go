//go:build integration
// +build integration

package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

type verificationRow struct {
	EmailVerifiedAt            *time.Time
	EmailVerificationTokenHash *string
	EmailVerificationSentAt    *time.Time
	SessionsValidFrom          *time.Time
	PasswordHash               *string
}

func readVerificationRow(t *testing.T, db *gorm.DB, id uuid.UUID) verificationRow {
	t.Helper()
	var row verificationRow
	require.NoError(t, db.Raw(`SELECT email_verified_at, email_verification_token_hash, email_verification_sent_at,
		sessions_valid_from, password_hash FROM users WHERE id = ?`, id).Scan(&row).Error)
	return row
}

func newSignUp(t *testing.T, db *gorm.DB) *participant.User {
	t.Helper()
	u := &participant.User{Name: "Ana", Email: uuid.NewString() + "@example.com", Role: participant.RoleParticipant}
	require.NoError(t, u.SetPassword("supersecret"))
	t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE email = ?`, u.Email) })
	return u
}

func verificationFor(now time.Time) (EmailVerification, string) {
	token, hash, _ := participant.NewEmailVerificationToken()
	return EmailVerification{TokenHash: hash, ExpiresAt: now.Add(24 * time.Hour), SentAt: now}, token
}

func TestCreateWithEmailVerification(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[GAR-21][ACC-E21] if the verification email cannot be sent, nothing is saved", func(t *testing.T) {
		u := newSignUp(t, db)
		v, _ := verificationFor(time.Now())
		var sawRow bool
		err := repo.CreateWithEmailVerification(u, &v, func() error {
			// The account is saved but not committed while the email is being sent.
			var n int64
			db.Raw(`SELECT COUNT(*) FROM users WHERE email = ?`, u.Email).Scan(&n)
			sawRow = n > 0
			return errors.New("smtp: connection refused")
		})
		assert.ErrorIs(t, err, ErrEmailSend)
		assert.False(t, sawRow, "outside the transaction the account is not visible before the email is sent")
		var n int64
		require.NoError(t, db.Raw(`SELECT COUNT(*) FROM users WHERE email = ?`, u.Email).Scan(&n).Error)
		assert.Zero(t, n, "the account is not created")
	})

	t.Run("[GAR-21][ACC-01] once the email is sent, the account is saved unverified with the hash of its link", func(t *testing.T) {
		u := newSignUp(t, db)
		v, token := verificationFor(time.Now())
		sent := 0
		require.NoError(t, repo.CreateWithEmailVerification(u, &v, func() error { sent++; return nil }))
		assert.Equal(t, 1, sent)
		row := readVerificationRow(t, db, u.ID)
		assert.Nil(t, row.EmailVerifiedAt)
		require.NotNil(t, row.EmailVerificationTokenHash)
		assert.Equal(t, participant.HashEmailVerificationToken(token), *row.EmailVerificationTokenHash)
		assert.NotEqual(t, token, *row.EmailVerificationTokenHash)
	})

	t.Run("[GAR-21][NOT-11] with emails disabled the account is saved without a link and without sending", func(t *testing.T) {
		u := newSignUp(t, db)
		require.NoError(t, repo.CreateWithEmailVerification(u, nil, func() error { t.Fatal("nothing is sent"); return nil }))
		row := readVerificationRow(t, db, u.ID)
		assert.Nil(t, row.EmailVerifiedAt)
		assert.Nil(t, row.EmailVerificationTokenHash)
	})

	t.Run("[ACC-E3] simultaneous sign-ups with the same email create one account; the others are refused as an existing email", func(t *testing.T) {
		email := uuid.NewString() + "@example.com"
		t.Cleanup(func() { db.Exec(`DELETE FROM users WHERE email = ?`, email) })
		const n = 4
		errs := make([]error, n)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				u := &participant.User{Name: "Ana", Email: email, Role: participant.RoleParticipant}
				v, _ := verificationFor(time.Now())
				<-start
				errs[i] = repo.CreateWithEmailVerification(u, &v, func() error {
					time.Sleep(50 * time.Millisecond) // the SMTP conversation, with the insert open
					return nil
				})
			}(i)
		}
		close(start)
		wg.Wait()
		created := 0
		for _, err := range errs {
			if err == nil {
				created++
			} else {
				assert.ErrorIs(t, err, ErrEmailAlreadyExists)
			}
		}
		assert.Equal(t, 1, created)
	})

	t.Run("[ACC-E3] an email that already has an account is refused", func(t *testing.T) {
		u := newSignUp(t, db)
		require.NoError(t, repo.CreateWithEmailVerification(u, nil, nil))
		again := &participant.User{Name: "Otra", Email: u.Email, Role: participant.RoleParticipant}
		assert.ErrorIs(t, repo.CreateWithEmailVerification(again, nil, nil), ErrEmailAlreadyExists)
	})
}

func TestVerifyEmailAndRenew(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)
	signedUp := func(t *testing.T, now time.Time) (*participant.User, string) {
		u := newSignUp(t, db)
		v, token := verificationFor(now)
		require.NoError(t, repo.CreateWithEmailVerification(u, &v, func() error { return nil }))
		return u, token
	}

	t.Run("[ACC-13] the link verifies the email once, deletes the token and leaves the sessions as they were", func(t *testing.T) {
		now := time.Now()
		u, token := signedUp(t, now)
		id, err := repo.VerifyEmail(participant.HashEmailVerificationToken(token), now.Add(time.Hour))
		require.NoError(t, err)
		assert.Equal(t, u.ID, id)
		row := readVerificationRow(t, db, u.ID)
		assert.NotNil(t, row.EmailVerifiedAt)
		assert.Nil(t, row.EmailVerificationTokenHash)
		assert.Nil(t, row.SessionsValidFrom)

		_, err = repo.VerifyEmail(participant.HashEmailVerificationToken(token), now.Add(time.Hour))
		assert.ErrorIs(t, err, ErrVerificationTokenInvalid)
	})

	t.Run("[ACC-E18] an expired link does not verify", func(t *testing.T) {
		now := time.Now()
		u, token := signedUp(t, now)
		_, err := repo.VerifyEmail(participant.HashEmailVerificationToken(token), now.Add(24*time.Hour))
		assert.ErrorIs(t, err, ErrVerificationTokenExpired)
		assert.Nil(t, readVerificationRow(t, db, u.ID).EmailVerifiedAt)
	})

	t.Run("[ACC-14][ACC-E19] two simultaneous requests for another link send one: the other waits for the row and finds the interval running", func(t *testing.T) {
		now := time.Now()
		u, _ := signedUp(t, now.Add(-time.Hour))
		var wg sync.WaitGroup
		var mu sync.Mutex
		sent, tooSoon := 0, 0
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, _ := verificationFor(now)
				err := repo.RenewEmailVerification(u.ID, v, time.Minute, func() error {
					time.Sleep(100 * time.Millisecond) // the SMTP conversation, holding the row
					return nil
				})
				mu.Lock()
				defer mu.Unlock()
				var soon *VerificationTooSoonError
				switch {
				case err == nil:
					sent++
				case errors.As(err, &soon):
					tooSoon++
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, 1, sent)
		assert.Equal(t, 1, tooSoon)
	})

	t.Run("[ACC-14][ACC-E21] a new link that cannot be sent leaves the previous one working", func(t *testing.T) {
		now := time.Now()
		u, first := signedUp(t, now.Add(-time.Hour))
		v, _ := verificationFor(now)
		err := repo.RenewEmailVerification(u.ID, v, time.Minute, func() error { return errors.New("smtp down") })
		assert.ErrorIs(t, err, ErrEmailSend)
		_, err = repo.VerifyEmail(participant.HashEmailVerificationToken(first), now)
		assert.NoError(t, err)
	})

	t.Run("[ACC-E20] an account already verified gets no new link", func(t *testing.T) {
		now := time.Now()
		u, token := signedUp(t, now.Add(-time.Hour))
		_, err := repo.VerifyEmail(participant.HashEmailVerificationToken(token), now)
		require.NoError(t, err)
		v, _ := verificationFor(now)
		assert.ErrorIs(t, repo.RenewEmailVerification(u.ID, v, time.Minute, func() error { return nil }), ErrEmailAlreadyVerified)
	})
}

func TestCredentialChangesInvalidateSessions(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[ACC-06][ACC-15][GAR-20] the reset link sets the password, verifies the email and moves sessions_valid_from in one write", func(t *testing.T) {
		u := newSignUp(t, db)
		require.NoError(t, repo.CreateWithEmailVerification(u, nil, nil))
		validFrom, found, err := repo.SessionsValidFrom(u.ID)
		require.NoError(t, err)
		require.True(t, found)
		assert.Nil(t, validFrom, "a new account keeps every session")

		require.NoError(t, u.SetPassword("newpassword123"))
		now := time.Now()
		require.NoError(t, repo.ClearPasswordResetToken(u, now))

		row := readVerificationRow(t, db, u.ID)
		require.NotNil(t, row.EmailVerifiedAt)
		require.NotNil(t, row.SessionsValidFrom)
		assert.Equal(t, now.UnixMicro(), row.SessionsValidFrom.UnixMicro())
		validFrom, _, err = repo.SessionsValidFrom(u.ID)
		require.NoError(t, err)
		assert.Equal(t, now.UnixMilli(), validFrom.UnixMilli())
	})

	t.Run("[GAR-18][ACC-04][ACC-15][INV-15] linking Google removes the password, verifies the email and invalidates the sessions in the same write", func(t *testing.T) {
		hash := "$2a$10$abcdefghijklmnopqrstuv"
		id := insertLinkTestUser(t, db, &hash, nil)
		now := time.Now()
		removed, err := repo.LinkGoogleIdentity(id, "g-"+id.String(), now)
		require.NoError(t, err)
		assert.True(t, removed)
		row := readVerificationRow(t, db, id)
		assert.Nil(t, row.PasswordHash)
		require.NotNil(t, row.EmailVerifiedAt)
		require.NotNil(t, row.SessionsValidFrom)
		assert.Equal(t, now.UnixMicro(), row.SessionsValidFrom.UnixMicro())
	})

	t.Run("[GAR-18] a link refused because another identity got there first changes nothing", func(t *testing.T) {
		other := "g-other-" + uuid.NewString()
		id := insertLinkTestUser(t, db, nil, &other)
		_, err := repo.LinkGoogleIdentity(id, "g-"+id.String(), time.Now())
		assert.ErrorIs(t, err, ErrGoogleIdentityAlreadyLinked)
		assert.Nil(t, readVerificationRow(t, db, id).SessionsValidFrom)
	})

	t.Run("an account that does not exist is reported as not found", func(t *testing.T) {
		_, found, err := repo.SessionsValidFrom(uuid.New())
		require.NoError(t, err)
		assert.False(t, found)
	})
}

func TestPasswordResetLinkStoredHashed(t *testing.T) {
	db := connectUserLinkTestDB(t)
	repo := NewPostgresUserRepository(db)

	t.Run("[GAR-22] the row holds the hash of the reset token, the token itself finds nothing, and the hash finds the account", func(t *testing.T) {
		u := newSignUp(t, db)
		require.NoError(t, repo.CreateWithEmailVerification(u, nil, nil))
		token, err := u.GeneratePasswordResetToken()
		require.NoError(t, err)
		require.NoError(t, repo.SavePasswordResetToken(u))

		var stored []struct{ PasswordResetTokenHash *string }
		require.NoError(t, db.Raw(`SELECT password_reset_token_hash FROM users WHERE id = ?`, u.ID).Scan(&stored).Error)
		require.Len(t, stored, 1)
		require.NotNil(t, stored[0].PasswordResetTokenHash)
		assert.NotEqual(t, token, *stored[0].PasswordResetTokenHash, "the token of the link is never stored")
		assert.Equal(t, participant.HashPasswordResetToken(token), *stored[0].PasswordResetTokenHash)

		_, err = repo.GetByResetTokenHash(token)
		assert.Error(t, err, "what the email carries is not what the database holds")
		found, err := repo.GetByResetTokenHash(participant.HashPasswordResetToken(token))
		require.NoError(t, err)
		assert.Equal(t, u.ID, found.ID)
	})

	t.Run("[651-AC-02][ACC-E7] consuming the link removes it: the same token finds nothing afterwards", func(t *testing.T) {
		u := newSignUp(t, db)
		require.NoError(t, repo.CreateWithEmailVerification(u, nil, nil))
		token, err := u.GeneratePasswordResetToken()
		require.NoError(t, err)
		require.NoError(t, repo.SavePasswordResetToken(u))

		require.NoError(t, u.SetPassword("newpassword123"))
		require.NoError(t, repo.ClearPasswordResetToken(u, time.Now()))

		_, err = repo.GetByResetTokenHash(participant.HashPasswordResetToken(token))
		assert.ErrorContains(t, err, "invalid or expired reset token")
	})
}
