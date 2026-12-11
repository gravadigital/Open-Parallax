package participant

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGlobalRoles(t *testing.T) {
	t.Run("[ACC-07] the only global roles are participant and admin", func(t *testing.T) {
		assert.True(t, RoleParticipant.IsValid())
		assert.True(t, RoleAdmin.IsValid())
		assert.False(t, Role("organizer").IsValid(), "the global role organizer no longer exists (DEC-21)")
		assert.Error(t, NewUser("Ana", "", "ana@example.com", Role("organizer")).Validate())
	})

	t.Run("[ACC-07] a new account has the global role participant", func(t *testing.T) {
		assert.Equal(t, RoleParticipant, NewParticipant("Ana", "", "ana@example.com").Role)
	})
}

func TestPasswordResetTokenIsStoredHashed(t *testing.T) {
	t.Run("[GAR-22] the account keeps only the SHA-256 hash of the reset token, never the token itself", func(t *testing.T) {
		u := NewParticipant("Ana", "", "ana@example.com")
		token, err := u.GeneratePasswordResetToken()
		require.NoError(t, err)

		assert.Len(t, token, 64, "the token in the link is 32 random bytes in hex")
		require.NotNil(t, u.PasswordResetTokenHash)
		assert.NotEqual(t, token, *u.PasswordResetTokenHash)
		assert.Equal(t, HashPasswordResetToken(token), *u.PasswordResetTokenHash, "the stored value is the hash of the token")
		assert.Equal(t, HashEmailVerificationToken(token), HashPasswordResetToken(token), "both links are hashed the same way")
		assert.True(t, u.IsPasswordResetTokenValid())

		u.ClearPasswordResetToken()
		assert.Nil(t, u.PasswordResetTokenHash)
		assert.False(t, u.IsPasswordResetTokenValid())
	})
}

func TestUserHasNoRolePermissionChecks(t *testing.T) {
	t.Run("[721-AC-01] the account has no role-based permission checks: whoever creates an event manages it, not only an admin", func(t *testing.T) {
		typ := reflect.TypeOf(&User{})
		for _, name := range []string{
			"CanCreateEvent", "CanManageParticipants", "CanModifyVotingConfiguration",
			"CanVote", "CanViewResults", "HasPermission",
		} {
			_, found := typ.MethodByName(name)
			assert.False(t, found,
				"%s.%s: permissions over an event come from authorship (U-03) and the event middlewares, not from the global role", typ, name)
		}
	})
}
