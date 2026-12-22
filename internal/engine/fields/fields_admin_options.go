package fields

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/db"
)

// attachFieldOptions aggiunge a ogni campo a scelta le opzioni e gli altri campi che usano lo stesso
// insieme di valori (anche fuori dal filtro).
func (s *Service) attachFieldOptions(ctx context.Context, tx pgx.Tx, list []FieldConfig) error {
	var sets []string
	for i := range list {
		if list[i].OptionSetID != nil {
			sets = append(sets, *list[i].OptionSetID)
		}
	}
	bySet := map[string][]string{}
	if len(sets) > 0 {
		keys, err := fieldsql.New(tx).FieldKeysOfSets(ctx, sets)
		if err != nil {
			return err
		}
		for _, k := range keys {
			bySet[k.OptionSetID] = append(bySet[k.OptionSetID], k.Key)
		}
	}
	opts, err := OptionsOf(ctx, tx, sets)
	if err != nil {
		return err
	}
	for i := range list {
		c := &list[i]
		if c.OptionSetID == nil {
			continue
		}
		c.Options = opts[*c.OptionSetID]
		for _, k := range bySet[*c.OptionSetID] {
			if k != c.Key {
				c.SharedWith = append(c.SharedWith, k)
			}
		}
	}
	return nil
}

func cleanOptions(in []OptionInput) ([]OptionInput, error) {
	seen := map[string]bool{}
	out := make([]OptionInput, 0, len(in))
	for _, o := range in {
		name, err := cleanName("options", o.Name, 100)
		if err != nil {
			return nil, core.TooLong("options", 100, "ogni opzione ha un nome (massimo 100 caratteri)")
		}
		if seen[strings.ToLower(name)] {
			return nil, core.Invalid("options", "opzione %q ripetuta", name)
		}
		seen[strings.ToLower(name)] = true
		if !ValidColor(o.Color) {
			return nil, core.InvalidValue("options", "colore %q non ammesso (accent, ok, flag, danger, muted, fg)", o.Color)
		}
		lb, err := core.CleanLabels("options", o.Labels, 100)
		if err != nil {
			return nil, err
		}
		o.Name = name
		o.Labels = lb
		out = append(out, o)
	}
	if len(out) > 500 {
		return nil, core.Invalid("options", "al massimo 500 opzioni")
	}
	return out, nil
}

// createFieldOptionSet dà a un campo a scelta l'insieme di valori: quello esistente indicato oppure
// uno nuovo con le opzioni date.
func createFieldOptionSet(ctx context.Context, q *fieldsql.Queries, in FieldInput, name string) (*string, error) {
	kind := in.DataType
	if in.OptionSetID != nil && *in.OptionSetID != "" {
		k, err := q.OptionSetKind(ctx, *in.OptionSetID)
		if err != nil {
			return nil, core.NotFound("option_set_id", "", "insieme di valori inesistente")
		}
		if k != kind {
			return nil, core.Invalid("option_set_id", "l'insieme di valori è di un altro genere (%s)", k)
		}
		return in.OptionSetID, nil
	}
	opts, err := cleanOptions(in.Options)
	if err != nil {
		return nil, err
	}
	sid := db.NewID()
	if err := q.InsertOptionSet(ctx, fieldsql.InsertOptionSetParams{ID: sid, Name: name, Kind: kind}); err != nil {
		return nil, err
	}
	for i, o := range opts {
		if err := q.InsertOption(ctx, fieldsql.InsertOptionParams{ID: db.NewID(), OptionSetID: sid, Name: o.Name, Color: o.Color,
			Ordinal: int32(i), Archived: o.Archived, Labels: core.LabelsJSON(o.Labels)}); err != nil {
			return nil, err
		}
	}
	return &sid, nil
}

// SaveOptions salva l'elenco delle opzioni del campo nell'ordine dato: aggiorna quelle con
// ID, aggiunge le nuove; quelle tolte si eliminano se nessun elemento le usa, altrimenti si
// archiviano (i valori restano leggibili).
func (s *Service) SaveOptions(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in []OptionInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, true)
	if err != nil {
		return nil, err
	}
	if f.optionSetID == nil {
		return nil, core.Invalid("options", "il campo «%s» non è a scelta", f.name)
	}
	opts, err := cleanOptions(in)
	if err != nil {
		return nil, err
	}
	q := fieldsql.New(tx)
	existing, err := q.LockOptionIDsOfSet(ctx, *f.optionSetID)
	if err != nil {
		return nil, err
	}
	kept := map[string]bool{}
	for _, o := range opts {
		if o.ID != "" {
			if !slices.Contains(existing, o.ID) {
				return nil, core.Invalid("options", "opzione %q non appartiene a questo campo", o.Name)
			}
			kept[o.ID] = true
		}
	}
	removed, archived, err := dropOptions(ctx, q, existing, kept, opts)
	if err != nil {
		return nil, err
	}
	// Prima si liberano i nomi delle opzioni da riscrivere (gli scambi di nome non violano
	// l'unicità), poi si scrivono nell'ordine dato.
	ids := make([]string, 0, len(kept))
	for id := range kept {
		ids = append(ids, id)
	}
	if err := q.ClearOptionNames(ctx, ids); err != nil {
		return nil, err
	}
	for i, o := range opts {
		if o.ID != "" {
			if err := q.UpdateOption(ctx, fieldsql.UpdateOptionParams{ID: o.ID, Name: o.Name, Color: o.Color, Ordinal: int32(i),
				Archived: o.Archived, Labels: core.LabelsJSON(o.Labels)}); err != nil {
				return nil, err
			}
			continue
		}
		if err := q.InsertOption(ctx, fieldsql.InsertOptionParams{ID: db.NewID(), OptionSetID: *f.optionSetID, Name: o.Name,
			Color: o.Color, Ordinal: int32(i), Archived: o.Archived, Labels: core.LabelsJSON(o.Labels)}); err != nil {
			return nil, err
		}
	}
	if err := auditField(ctx, tx, actor, "field.options", f.id, FieldOptionsAudit{Key: f.key, Options: len(opts),
		Removed: removed, Archived: archived}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// dropOptions toglie le opzioni che l'elenco nuovo non cita: quelle in uso si archiviano (i valori
// restano leggibili), le altre si eliminano. Restituisce quante di ciascun genere.
func dropOptions(ctx context.Context, q *fieldsql.Queries, existing []string, kept map[string]bool, opts []OptionInput) (removed, archived int, err error) {
	for _, id := range existing {
		if kept[id] {
			continue
		}
		usage, err := q.OptionUsage(ctx, id)
		if err != nil {
			return 0, 0, err
		}
		if !usage.Used {
			if err := q.DeleteOption(ctx, id); err != nil {
				return 0, 0, err
			}
			removed++
			continue
		}
		// Un'opzione usata non si elimina: resta archiviata, in fondo, e i valori restano leggibili.
		for _, o := range opts {
			if strings.EqualFold(o.Name, usage.Name) {
				return 0, 0, core.Invalid("options", "«%s» è un'opzione usata che stai togliendo: tienila (anche archiviata) invece di crearne una nuova con lo stesso nome", usage.Name)
			}
		}
		if err := q.ArchiveOption(ctx, id); err != nil {
			return 0, 0, err
		}
		archived++
	}
	return removed, archived, nil
}
