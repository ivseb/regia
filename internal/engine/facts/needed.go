package facts

import (
	"context"
	"slices"
	"strings"

	"regia/internal/engine/core"
)

const rolePrefix = "role."

// neededFor sceglie, tra i fornitori di un tipo, quelli che servono ai fatti chiesti con WithFactKeys, e dice se
// servono i ruoli. Chi non dichiara i fatti che produce si interroga sempre.
func neededFor(ctx context.Context, sources []core.FactsSource) (roles bool, needed []core.FactsSource) {
	keys, limited := core.FactKeys(ctx)
	if !limited {
		return true, sources
	}
	for _, src := range sources {
		if len(src.Keys) == 0 || slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(src.Keys, k) }) {
			needed = append(needed, src)
		}
	}
	return slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, rolePrefix) }), needed
}

// typeFields tiene i campi di un tipo per chi calcola i fatti di molti elementi di fila.
type typeFields struct{ typeID string }
