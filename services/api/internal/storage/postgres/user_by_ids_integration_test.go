//go:build integration
// +build integration

package postgres

import (
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetByIDs_ReadsTheAccountsInOneQuery(t *testing.T) {
	t.Run("[EXP-02] the accounts of the ids, leaving out an id without an account", func(t *testing.T) {
		db := connectUserLinkTestDB(t)
		repo := NewPostgresUserRepository(db)
		a := insertNameTestUser(t, db, "Autora "+uuid.NewString()[:8], true)
		b := insertNameTestUser(t, db, "Autor "+uuid.NewString()[:8], false)

		users, err := repo.GetByIDs([]uuid.UUID{a, b, uuid.New()})
		require.NoError(t, err)
		ids := []string{}
		for _, u := range users {
			ids = append(ids, u.ID.String())
		}
		sort.Strings(ids)
		want := []string{a.String(), b.String()}
		sort.Strings(want)
		assert.Equal(t, want, ids)

		none, err := repo.GetByIDs(nil)
		require.NoError(t, err)
		assert.Empty(t, none)
	})
}
