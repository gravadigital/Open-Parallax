package postgres

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVotingResultsRepository_HasNoOwnCalculation(t *testing.T) {
	t.Run("[717-AC-01] the results repository only stores and reads results: it has no calculation of its own that stores an empty result", func(t *testing.T) {
		iface := reflect.TypeOf((*VotingResultsRepository)(nil)).Elem()
		impl := reflect.TypeOf(&PostgresVotingResultsRepository{})
		for _, typ := range []reflect.Type{iface, impl} {
			for i := 0; i < typ.NumMethod(); i++ {
				assert.NotContains(t, typ.Method(i).Name, "Calculate",
					"%s.%s: results are calculated only by the voting service (RES-02 to RES-04)", typ, typ.Method(i).Name)
			}
		}
	})
}
