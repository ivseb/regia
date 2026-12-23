package facts

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/fields"
)

// ReadableValues dà il nome dei valori che da soli sono solo identificatori (scelte, persone, gruppi,
// elementi), per i campi indicati. Gli altri si leggono già dal valore e qui non ci sono.
func ReadableValues(ctx context.Context, tx pgx.Tx, defs []fields.FieldDef, values map[string]any) (map[string]string, error) {
	labels, err := refLabels(ctx, tx, defs, func(d fields.FieldDef) any { return values[d.Key] })
	if err != nil {
		return nil, err
	}
	var sets []string
	for _, d := range defs {
		if d.OptionSetID != nil {
			sets = append(sets, *d.OptionSetID)
		}
	}
	opts, err := fields.OptionsOf(ctx, tx, sets)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range defs {
		if d.OptionSetID == nil && labels[d.Key] == nil {
			continue
		}
		var names []string
		for _, v := range readableRefValues(d, fields.StringsOf(values[d.Key]), opts, labels) {
			names = append(names, fmt.Sprint(v))
		}
		if len(names) > 0 {
			out[d.Key] = strings.Join(names, ", ")
		}
	}
	return out, nil
}
