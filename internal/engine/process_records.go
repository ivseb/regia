package engine

import (
	"regia/internal/engine/internal/processsql"
)

// variantCand è un processo pubblicato che può applicarsi a un elemento: la condizione
// di applicabilità e la versione in vigore.
type variantCand struct {
	id, name, when, versionID string
	number                    int
}

func newProcessCandidate(r processsql.PublishedProcessCandidatesRow) variantCand {
	return variantCand{id: r.ID, name: r.Name, when: r.AppliesWhen, versionID: r.VersionID, number: int(r.Number)}
}

// namedKeys converte coppie chiave/nome lette dal database nel tipo della risposta.
func namedKeys[T any](rows []T, key func(T) string, name func(T) string) []NamedKey {
	out := make([]NamedKey, 0, len(rows))
	for _, r := range rows {
		out = append(out, NamedKey{Key: key(r), Name: name(r)})
	}
	return out
}
