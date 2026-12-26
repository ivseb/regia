package tools

import (
	"context"
	"fmt"
	"strings"

	"regia/internal/ai/internal/aisql"

	"github.com/jackc/pgx/v5"
)

// categoryNames: le categorie delle fasi come le legge il modello.
var categoryNames = []struct{ Key, Name string }{
	{"todo", "da fare"},
	{"in_progress", "in corso"},
	{"done", "chiuse"},
	{"cancelled", "annullate"},
}

// maxCatalogTypes: oltre, il catalogo si tronca (la query resta possibile con «search»).
const maxCatalogTypes = 80

// Catalog è il catalogo dell'assistente: i tipi di elemento del tenant con le loro fasi, raggruppate per
// categoria. Va nelle istruzioni (uguale fra le domande dello stesso tenant, quindi resta nella
// cache del prompt) così il modello scrive la query giusta al primo colpo invece di provare
// tipi e fasi a tentativi, un giro dopo l'altro. Niente conteggi: direbbero quanti elementi ci
// sono anche fra quelli che la persona non può vedere.
func Catalog(ctx context.Context, tx pgx.Tx) (string, error) {
	rows, err := aisql.New(tx).AssistantCatalog(ctx)
	if err != nil {
		return "", err
	}
	type typeRow struct {
		key, name string
		phases    map[string][]string
	}
	var types []*typeRow
	for _, r := range rows {
		if len(types) == 0 || types[len(types)-1].key != r.Key {
			types = append(types, &typeRow{key: r.Key, name: r.Name, phases: map[string][]string{}})
		}
		if r.Phase != nil {
			t := types[len(types)-1]
			t.phases[r.Category] = append(t.phases[r.Category], *r.Phase)
		}
	}
	var b strings.Builder
	b.WriteString("Tipi di elemento (chiave per «tipo:», nome) e fasi per categoria:\n")
	for i, t := range types {
		if i == maxCatalogTypes {
			fmt.Fprintf(&b, "(altri %d tipi)\n", len(types)-i)
			break
		}
		fmt.Fprintf(&b, "- %s (%s)", t.key, t.name)
		var parts []string
		for _, c := range categoryNames {
			if ps := t.phases[c.Key]; len(ps) > 0 {
				parts = append(parts, c.Name+": "+strings.Join(ps, ", "))
			}
		}
		if len(parts) > 0 {
			b.WriteString(" — " + strings.Join(parts, "; "))
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}
