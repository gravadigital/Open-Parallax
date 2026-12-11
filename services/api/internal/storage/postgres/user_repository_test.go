package postgres

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUserRepository_HasNoWholeRowUpdate(t *testing.T) {
	t.Run("[718-AC-01] the user repository has no operation that saves the whole account row: a stale copy cannot undo a Google linking", func(t *testing.T) {
		iface := reflect.TypeOf((*UserRepository)(nil)).Elem()
		impl := reflect.TypeOf(&PostgresUserRepository{})
		for _, typ := range []reflect.Type{iface, impl} {
			for _, name := range []string{"Update", "Save"} {
				_, found := typ.MethodByName(name)
				assert.False(t, found,
					"%s.%s: each change to an account writes only its own columns, so it cannot restore the password nor remove the Google identity (GAR-18)", typ, name)
			}
		}
	})
}
