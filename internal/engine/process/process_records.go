package process

import (
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/visibility"
)

// VariantCand è un processo pubblicato che può applicarsi a un elemento: la condizione
// di applicabilità e la versione in vigore.
type VariantCand struct {
	id, Name, When, VersionID string
	number                    int
}

func newProcessCandidate(r processsql.PublishedProcessCandidatesRow) VariantCand {
	return VariantCand{id: r.ID, Name: r.Name, When: r.AppliesWhen, VersionID: r.VersionID, number: int(r.Number)}
}

// namedKeys converte coppie chiave/nome lette dal database nel tipo della risposta.
func namedKeys[T any](rows []T, key func(T) string, name func(T) string) []visibility.NamedKey {
	out := make([]visibility.NamedKey, 0, len(rows))
	for _, r := range rows {
		out = append(out, visibility.NamedKey{Key: key(r), Name: name(r)})
	}
	return out
}
