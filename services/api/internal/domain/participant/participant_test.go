package participant

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
