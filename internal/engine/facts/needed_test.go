package facts

import (
	"context"
	"testing"

	"regia/internal/engine/core"
)

func TestNeededForAsksOnlyWhoProducesTheFacts(t *testing.T) {
	sources := []core.FactsSource{{Keys: []string{"dependents", "time"}}, {Keys: []string{"services"}}, {}}
	for name, c := range map[string]struct {
		ctx     context.Context
		roles   bool
		sources int
	}{
		"senza limite servono tutti":            {context.Background(), true, 3},
		"un fatto: chi lo dà e chi non dice":    {core.WithFactKeys(context.Background(), []string{"time"}), false, 2},
		"nessun fatto dei moduli":               {core.WithFactKeys(context.Background(), []string{"state"}), false, 1},
		"i ruoli si leggono se chiesti":         {core.WithFactKeys(context.Background(), []string{"role.owner"}), true, 1},
		"una condizione vuota non chiede nulla": {core.WithFactKeys(context.Background(), []string{}), false, 1},
		"il limite si toglie":                   {core.WithFactKeys(core.WithFactKeys(context.Background(), []string{"time"}), nil), true, 3},
	} {
		if roles, got := neededFor(c.ctx, sources); roles != c.roles || len(got) != c.sources {
			t.Errorf("%s: ruoli %v, %d fornitori", name, roles, len(got))
		}
	}
}
